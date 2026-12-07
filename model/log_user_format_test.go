package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatUserLogsHidesSensitiveRelayContent(t *testing.T) {
	logs := []*Log{
		{
			Type:        LogTypeConsume,
			Content:     `{"messages":[{"role":"user","content":"secret"}]}`,
			ChannelName: "primary",
			Other:       `{"admin_info":{"channel":1},"audit_info":{"route":"/v1/chat"},"stream_status":{"status":"ok"},"request_body":{"input":"secret"},"group":"default"}`,
		},
		{
			Type:    LogTypeError,
			Content: `{"error":"upstream rejected request","request":"secret"}`,
		},
		{
			Type:    LogTypeLogin,
			Content: "User login succeeded",
		},
	}

	require.NotPanics(t, func() {
		formatUserLogs(logs, 10)
	})

	assert.Equal(t, "", logs[0].Content)
	assert.Equal(t, "", logs[0].ChannelName)
	assert.JSONEq(t, `{"group":"default"}`, logs[0].Other)
	assert.Equal(t, 11, logs[0].Id)

	assert.Equal(t, "", logs[1].Content)
	assert.Equal(t, 12, logs[1].Id)

	assert.Equal(t, "User login succeeded", logs[2].Content)
	assert.Equal(t, 13, logs[2].Id)
}

func TestFormatUserLogsSanitizesUserRouteMarkupAndPreservesDiscount(t *testing.T) {
	logs := []*Log{
		{
			Type:  LogTypeConsume,
			Other: `{"route_line_billing_mode":"ratio","route_line_ratio":0.5,"user_route_ratio":1.2,"user_route_ratio_source":"global"}`,
		},
		{
			Type:  LogTypeConsume,
			Other: `{"route_line_billing_mode":"per_request","route_line_price":0.05,"user_route_ratio":1.5,"user_route_ratio_source":"line"}`,
		},
		{
			Type:  LogTypeConsume,
			Other: `{"route_line_billing_mode":"ratio","route_line_ratio":0.5,"user_route_ratio":0.6,"user_route_ratio_source":"line"}`,
		},
		{
			Type:  LogTypeConsume,
			Other: `{"billing_mode":"tiered_expr","route_line_billing_mode":"expression","user_route_ratio":1.5,"user_route_ratio_source":"line"}`,
		},
	}

	formatUserLogs(logs, 0)

	// Ratio markup merged into route_line_ratio (0.5 * 1.2 = 0.6) and user_route_ratio fields stripped
	assert.JSONEq(t, `{"route_line_billing_mode":"ratio","route_line_ratio":0.6}`, logs[0].Other)
	// Per-request markup merged into route_line_price (0.05 * 1.5 = 0.075) and user_route_ratio fields stripped
	assert.JSONEq(t, `{"route_line_billing_mode":"per_request","route_line_price":0.075}`, logs[1].Other)
	// Discount (< 1) preserved for friendly display
	assert.JSONEq(t, `{"route_line_billing_mode":"ratio","route_line_ratio":0.5,"user_route_ratio":0.6,"user_route_ratio_source":"line"}`, logs[2].Other)
	// Expression markup merged into route_line_expression_multiplier and user_route_ratio fields stripped
	assert.JSONEq(t, `{"billing_mode":"tiered_expr","route_line_billing_mode":"expression","route_line_expression_multiplier":1.5}`, logs[3].Other)
}
