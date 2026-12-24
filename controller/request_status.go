package controller

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

var requestIDPattern = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")

func beginRelayTracking(c *gin.Context) (*service.RequestTracker, *types.NewAPIError) {
	// Leave the standard X-Client-Request-Id untouched, including SDK retries.
	ids := c.Request.Header.Values(common.ClientRequestIdKey)
	if len(ids) == 0 || c.Request.Method != http.MethodPost || c.GetInt("token_id") <= 0 {
		return nil, nil
	}
	if len(ids) != 1 || !requestIDPattern.MatchString(ids[0]) {
		return nil, types.NewErrorWithStatusCode(errors.New("invalid "+common.ClientRequestIdKey), types.ErrorCodeInvalidRequest, http.StatusBadRequest)
	}
	// Never opt a chained gateway into tracking via wildcard passthrough.
	c.Request.Header.Del(common.ClientRequestIdKey)
	tracker, err := service.BeginRequestTracking(c, ids[0])
	if errors.Is(err, service.ErrDuplicateClientRequest) {
		return nil, types.NewErrorWithStatusCode(err, "duplicate_client_request_id", http.StatusConflict)
	}
	if err != nil {
		logger.LogError(c, "register request: "+err.Error())
		return nil, types.NewErrorWithStatusCode(service.ErrTrackingUnavailable, "request_tracking_unavailable", http.StatusServiceUnavailable)
	}
	return tracker, nil
}

func GetRequestStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	query := c.Request.URL.Query()
	ids, clients := query["request_id"], query["client_request_id"]
	id, clientID := query.Get("request_id"), query.Get("client_request_id")
	if len(ids)+len(clients) != 1 || !requestIDPattern.MatchString(id+clientID) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Provide exactly one valid request_id or client_request_id"})
		return
	}
	status, err := service.LookupRequestStatus(c.Request.Context(), c.GetInt("id"), c.GetInt("token_id"), id, clientID)
	if err != nil {
		logger.LogError(c, "query request status: "+err.Error())
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": service.ErrTrackingUnavailable.Error()})
		return
	}
	common.ApiSuccess(c, status)
}
