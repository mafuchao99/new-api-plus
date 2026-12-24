package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
)

const (
	requestTrackerKey = "relay_request_tracker"
	requestRetention  = 24 * time.Hour
)

var (
	ErrDuplicateClientRequest = errors.New(common.ClientRequestIdKey + " already used by this API key")
	ErrTrackingUnavailable    = errors.New("request tracking unavailable")
)

type RequestStatus struct {
	RequestID       string `json:"request_id,omitempty"`
	ClientRequestID string `json:"client_request_id,omitempty"`
	Model           string `json:"model,omitempty"`
	Status          string `json:"status"`
	BillingStatus   string `json:"billing_status"`
	Quota           *int   `json:"quota,omitempty"`
	CreatedAt       int64  `json:"created_at,omitempty"`
	CompletedAt     int64  `json:"completed_at,omitempty"`
	// A consumption log can exist even when settlement failed.
	RecordedQuota *int `json:"recorded_quota,omitempty"`
}

// Only the server ID owns the state. A late refund cannot overwrite a new
// request which reused the same client ID after expiry.
type RequestTracker struct {
	mu           sync.Mutex
	key          string
	state        RequestStatus
	refundStatus string
	violationFee bool
}

func requestScope(userID, tokenID int) string {
	return fmt.Sprintf("request:track:{%d:%d}:", userID, tokenID)
}

// Reserve the client ID and create a queryable record in one Redis operation.
var reserveRequest = redis.NewScript(`
if redis.call("EXISTS", KEYS[1]) == 1 then return 0 end
redis.call("SET", KEYS[2], ARGV[2], "EX", ARGV[3])
redis.call("SET", KEYS[1], ARGV[1], "EX", ARGV[3])
return 1
`)

func BeginRequestTracking(c *gin.Context, clientID string) (*RequestTracker, error) {
	id := c.GetString(common.RequestIdKey)
	userID, tokenID := c.GetInt("id"), c.GetInt("token_id")
	if !common.RedisEnabled || common.RDB == nil || id == "" || userID <= 0 || tokenID <= 0 {
		return nil, ErrTrackingUnavailable
	}
	scope := requestScope(userID, tokenID)
	t := &RequestTracker{
		key: scope + "id:" + id,
		state: RequestStatus{
			RequestID:       id,
			ClientRequestID: clientID,
			Model:           common.GetContextKeyString(c, constant.ContextKeyOriginalModel),
			CreatedAt:       common.GetTimestamp(),
			Status:          "processing",
			BillingStatus:   "unknown",
		},
	}
	data, err := common.Marshal(t.state)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	keys := []string{scope + "client:" + clientID, t.key}
	ok, err := reserveRequest.Run(ctx, common.RDB, keys, id, data, int(requestRetention/time.Second)).Int()
	if err != nil {
		return nil, err
	}
	if ok == 0 {
		return nil, ErrDuplicateClientRequest
	}
	// Until a billing event occurs, only a validation or relay failure
	// can be classified as not charged.
	t.state.BillingStatus = ""
	c.Set(requestTrackerKey, t)
	return t, nil
}

func requestTracker(c *gin.Context) *RequestTracker {
	if c == nil {
		return nil
	}
	t, _ := common.GetContextKeyType[*RequestTracker](c, requestTrackerKey)
	return t
}

// Writes must survive a disconnected client. Keep the original registration
// deadline and never recreate records after expiry or eviction.
func (t *RequestTracker) saveLocked() {
	state := t.state
	// A separate fee is the final amount only once the precharge is
	// confirmed refunded, regardless of which callback finished first.
	if t.refundStatus != "" && !(t.refundStatus == "refunded" && t.violationFee) {
		state.BillingStatus = t.refundStatus
		state.Quota = nil
	}
	data, err := common.Marshal(state)
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		err = common.RDB.SetXX(ctx, t.key, data, redis.KeepTTL).Err()
	}
	if err != nil {
		common.SysError(fmt.Sprintf("update request tracking %s: %v", t.state.RequestID, err))
	}
}

func (t *RequestTracker) precharged() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.state.BillingStatus = "pre_charged"
	t.saveLocked()
}

func (t *RequestTracker) settlement(quota int, err error, violationFee bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.violationFee = violationFee
	switch {
	case err != nil:
		t.state.BillingStatus = "unknown"
		t.state.Quota = nil
	case quota > 0:
		t.state.BillingStatus = "charged"
		t.state.Quota = &quota
	default:
		t.state.BillingStatus = "not_charged"
		t.state.Quota = &quota
	}
}

// Refund runs concurrently with the final error handler. Publish the result
// only after the handler has checked whether a separate fee applies.
func (t *RequestTracker) refund(status string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.refundStatus = status
	if t.state.CompletedAt != 0 {
		t.saveLocked()
	}
}

func (t *RequestTracker) Finish(status string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.state.Status = status
	t.state.CompletedAt = common.GetTimestamp()
	switch t.state.BillingStatus {
	case "":
		t.state.BillingStatus = "unknown"
		if status == "failed" {
			t.state.BillingStatus = "not_charged"
		}
	case "pre_charged":
		t.state.BillingStatus = "unknown"
	}
	t.saveLocked()
}

func LookupRequestStatus(ctx context.Context, userID, tokenID int, id, clientID string) (RequestStatus, error) {
	result := RequestStatus{Status: "unknown", BillingStatus: "unknown"}
	if userID <= 0 || tokenID <= 0 {
		return result, ErrTrackingUnavailable
	}
	if common.RedisEnabled && common.RDB != nil {
		scope := requestScope(userID, tokenID)
		if clientID != "" {
			var err error
			id, err = common.RDB.Get(ctx, scope+"client:"+clientID).Result()
			if err == redis.Nil {
				return result, nil
			}
			if err != nil {
				return result, err
			}
		}
		data, err := common.RDB.Get(ctx, scope+"id:"+id).Bytes()
		if err == nil {
			if err := common.Unmarshal(data, &result); err != nil {
				return RequestStatus{}, err
			}
			// A crashed worker or a lost Redis update must not leave
			// clients polling an apparently active request for a full day.
			if result.Status == "processing" && time.Since(time.Unix(result.CreatedAt, 0)) > time.Hour {
				result.Status, result.BillingStatus = "unknown", "unknown"
			}
			if result.BillingStatus == "refunding" && time.Since(time.Unix(result.CompletedAt, 0)) > 5*time.Minute {
				result.BillingStatus = "unknown"
			}
			return result, nil
		}
		if err != redis.Nil {
			return result, err
		}
	} else if clientID != "" {
		return result, ErrTrackingUnavailable
	}

	// Historical requests have no tracker. A channel error can be followed
	// by a retry, and a consumption log alone cannot prove settlement.
	log, err := model.FindRequestConsumption(ctx, userID, tokenID, id)
	if err != nil || log == nil {
		return result, err
	}
	result.RequestID, result.Model = id, log.ModelName
	result.RecordedQuota = &log.Quota
	return result, nil
}
