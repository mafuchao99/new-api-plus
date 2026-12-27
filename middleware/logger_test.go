package middleware

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeLogPathRedactsQueryKeys(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "no query string",
			in:   "/v1beta/decisions",
			want: "/v1beta/decisions",
		},
		{
			name: "non-sensitive query preserved",
			in:   "/v1beta/models/gemini-2.5-flash:streamGenerateContent?alt=sse",
			want: "/v1beta/models/gemini-2.5-flash:streamGenerateContent?alt=sse",
		},
		{
			name: "key query redacted while keeping alt",
			in:   "/v1beta/decisions?key=sk-secret123&alt=sse",
			want: "/v1beta/decisions?alt=sse&key=%5BREDACTED%5D",
		},
		{
			name: "case-insensitive api_key redacted",
			in:   "/v1/decisions?API_KEY=sk-secret456",
			want: "/v1/decisions?API_KEY=%5BREDACTED%5D",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, sanitizeLogPath(tc.in))
			assert.NotContains(t, sanitizeLogPath(tc.in), "sk-secret")
		})
	}
}
