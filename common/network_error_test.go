package common

import (
	"errors"
	"net"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPublicErrorAndTextRedactsNetworkDetails(t *testing.T) {
	t.Parallel()

	t.Run("typed net and url errors", func(t *testing.T) {
		urlErr := &url.Error{Op: "Post", URL: "http://127.0.0.1:8080/v1/responses", Err: errors.New("EOF")}
		assert.True(t, IsNetworkError(urlErr))
		assert.Equal(t, NetworkErrorMessage, PublicError(urlErr).Error())

		opErr := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
		assert.True(t, IsNetworkError(opErr))
		assert.Equal(t, NetworkErrorMessage, PublicError(opErr).Error())
	})

	t.Run("formatted diagnostic strings", func(t *testing.T) {
		cases := []string{
			`dial tcp 127.0.0.1:8080: connect: connection refused`,
			`read tcp sub2-bridge:80: i/o timeout`,
			`Post "http://sub2-bridge/v1/responses": EOF`,
			`lookup internal.svc on 10.0.0.2:53: no such host`,
			`x509: certificate signed by unknown authority`,
		}
		for _, msg := range cases {
			assert.Equal(t, NetworkErrorMessage, PublicErrorText(msg), msg)
		}
		assert.Equal(t, "Overloaded", PublicErrorText("Overloaded"))
	})

	t.Run("json diagnostic field redaction preserves non-diagnostic fields", func(t *testing.T) {
		raw := `{"route_line_id":2,"model_price":1.25,"stream_status":{"status":"error","end_reason":"scanner_error","end_error":"read tcp 127.0.0.1:8080: i/o timeout","errors":["dial tcp sub2-bridge:80: connect: connection refused","Overloaded"]}}`
		redacted := PublicErrorFieldsJSON(raw)
		assert.JSONEq(t, `{"route_line_id":2,"model_price":1.25,"stream_status":{"status":"error","end_reason":"scanner_error","end_error":"Network connection failed or server not responding","errors":["Network connection failed or server not responding","Overloaded"]}}`, redacted)
	})
}
