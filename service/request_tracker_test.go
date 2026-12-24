package service

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func trackingRedis(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	server := miniredis.RunT(t)
	enabled, old := common.RedisEnabled, common.RDB
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	common.RedisEnabled, common.RDB = true, client
	t.Cleanup(func() {
		common.RedisEnabled, common.RDB = enabled, old
		require.NoError(t, client.Close())
	})
	return server
}

func trackedImageRequest(id string, token int) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/images/generations", nil)
	c.Set("id", 1)
	c.Set("token_id", token)
	c.Set(common.RequestIdKey, id)
	c.Set("original_model", "gpt-image-1")
	return c
}

func TestRequestTrackingConcurrentReservationAndExpiry(t *testing.T) {
	server := trackingRedis(t)
	results := make(chan error, 2)
	for _, id := range []string{"one", "two"} {
		c := trackedImageRequest(id, 11)
		go func() {
			_, err := BeginRequestTracking(c, "image-job")
			results <- err
		}()
	}
	first, second := <-results, <-results
	require.ElementsMatch(t, []error{nil, ErrDuplicateClientRequest}, []error{first, second})
	status, err := LookupRequestStatus(t.Context(), 1, 11, "", "image-job")
	require.NoError(t, err)
	assert.Contains(t, []string{"one", "two"}, status.RequestID)
	assert.Equal(t, "processing", status.Status)
	assert.Equal(t, "gpt-image-1", status.Model)

	other, err := LookupRequestStatus(t.Context(), 1, 12, "", "image-job")
	require.NoError(t, err)
	assert.Equal(t, "unknown", other.Status)
	assert.Empty(t, other.RequestID)
	old, err := BeginRequestTracking(trackedImageRequest("three", 12), "image-job")
	require.NoError(t, err)
	server.FastForward(23 * time.Hour)
	old.Finish("failed")
	_, err = BeginRequestTracking(trackedImageRequest("four", 12), "image-job")
	require.ErrorIs(t, err, ErrDuplicateClientRequest)
	server.FastForward(time.Hour)
	_, err = BeginRequestTracking(trackedImageRequest("five", 12), "image-job")
	require.NoError(t, err)
	old.refund("refunded")
	status, err = LookupRequestStatus(t.Context(), 1, 12, "", "image-job")
	require.NoError(t, err)
	assert.Equal(t, "five", status.RequestID)
	assert.Equal(t, "processing", status.Status)
}

type trackingFunding struct {
	WalletFunding
	refundResult chan error
	settleErr    error
}

func (f *trackingFunding) Refund() error    { return <-f.refundResult }
func (f *trackingFunding) Settle(int) error { return f.settleErr }

func TestRequestTrackingSettlementAfterDisconnect(t *testing.T) {
	for _, tc := range []struct {
		name  string
		quota int
		err   error
		want  string
	}{
		{"paid", 25, nil, "charged"},
		{"free", 0, nil, "not_charged"},
		{"settlement failed", 30, errors.New("settlement failed"), "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trackingRedis(t)
			c := trackedImageRequest("one", 11)
			ctx, cancel := context.WithCancel(c.Request.Context())
			c.Request = c.Request.WithContext(ctx)
			tracker, err := BeginRequestTracking(c, "image-job")
			require.NoError(t, err)
			cancel()
			info := &relaycommon.RelayInfo{UserQuota: 100000000, IsPlayground: true}
			info.Billing = &BillingSession{relayInfo: info, funding: &trackingFunding{settleErr: tc.err}, preConsumedQuota: 25}
			err = SettleBilling(c, info, tc.quota)
			require.ErrorIs(t, err, tc.err)
			tracker.Finish("succeeded")
			got, err := LookupRequestStatus(t.Context(), 1, 11, "one", "")
			require.NoError(t, err)
			assert.Equal(t, "succeeded", got.Status)
			assert.Equal(t, tc.want, got.BillingStatus)
			assert.Equal(t, "image-job", got.ClientRequestID)
			assert.Positive(t, got.CompletedAt)
			if tc.err != nil {
				assert.Nil(t, got.Quota)
			} else {
				require.NotNil(t, got.Quota)
				assert.Equal(t, tc.quota, *got.Quota)
			}
		})
	}
}

func TestRequestTrackingWaitsForRefundConfirmation(t *testing.T) {
	for _, tc := range []struct {
		want string
		err  error
	}{
		{"refunded", nil}, {"unknown", errors.New("refund failed")},
	} {
		t.Run(tc.want, func(t *testing.T) {
			trackingRedis(t)
			c := trackedImageRequest("one", 11)
			tracker, err := BeginRequestTracking(c, "image-job")
			require.NoError(t, err)
			tracker.precharged()
			got, err := LookupRequestStatus(t.Context(), 1, 11, "", "image-job")
			require.NoError(t, err)
			assert.Equal(t, "pre_charged", got.BillingStatus)
			funding := &trackingFunding{refundResult: make(chan error, 1)}
			info := &relaycommon.RelayInfo{IsPlayground: true}
			session := &BillingSession{relayInfo: info, funding: funding, tokenConsumed: 25}
			session.Refund(c)
			tracker.Finish("failed")
			got, err = LookupRequestStatus(t.Context(), 1, 11, "", "image-job")
			require.NoError(t, err)
			assert.Equal(t, "failed", got.Status)
			assert.Equal(t, "refunding", got.BillingStatus)
			funding.refundResult <- tc.err
			require.EventuallyWithT(t, func(check *assert.CollectT) {
				got, err := LookupRequestStatus(t.Context(), 1, 11, "one", "")
				assert.NoError(check, err)
				assert.Equal(check, tc.want, got.BillingStatus)
				assert.Equal(check, "failed", got.Status)
			}, 2*time.Second, 5*time.Millisecond)
		})
	}
}

func TestRequestTrackingSeparateFeeAndRefund(t *testing.T) {
	for _, tc := range []struct {
		name         string
		refundFirst  bool
		refundStatus string
		want         string
	}{
		{"fee before refund", false, "refunded", "charged"},
		{"refund before fee", true, "refunded", "charged"},
		{"unconfirmed refund", false, "unknown", "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trackingRedis(t)
			c := trackedImageRequest("one", 11)
			tracker, err := BeginRequestTracking(c, "image-job")
			require.NoError(t, err)
			tracker.refund("refunding")
			if tc.refundFirst {
				tracker.refund(tc.refundStatus)
			}
			tracker.settlement(5, nil, true)
			tracker.Finish("failed")
			if !tc.refundFirst {
				pending, err := LookupRequestStatus(t.Context(), 1, 11, "", "image-job")
				require.NoError(t, err)
				assert.Equal(t, "refunding", pending.BillingStatus)
				assert.Nil(t, pending.Quota)
				tracker.refund(tc.refundStatus)
			}
			status, err := LookupRequestStatus(t.Context(), 1, 11, "", "image-job")
			require.NoError(t, err)
			assert.Equal(t, "failed", status.Status)
			assert.Equal(t, tc.want, status.BillingStatus)
			if tc.want == "charged" {
				require.NotNil(t, status.Quota)
				assert.Equal(t, 5, *status.Quota)
			} else {
				assert.Nil(t, status.Quota)
			}
		})
	}
}
