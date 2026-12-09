package middleware

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetModelRequestIsStream(t *testing.T) {
	gin.SetMode(gin.TestMode)

	makeMultipartBody := func(t *testing.T, fields map[string]string) (*bytes.Buffer, string) {
		t.Helper()
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		for k, v := range fields {
			require.NoError(t, writer.WriteField(k, v))
		}
		require.NoError(t, writer.Close())
		return &buf, writer.FormDataContentType()
	}

	t.Run("json stream values", func(t *testing.T) {
		cases := []struct {
			name       string
			body       string
			wantStream bool
		}{
			{name: "boolean true", body: `{"model":"gpt-4o","stream":true}`, wantStream: true},
			{name: "boolean false", body: `{"model":"gpt-4o","stream":false}`, wantStream: false},
			{name: "omitted", body: `{"model":"gpt-4o"}`, wantStream: false},
			{name: "integer 1 is not stream", body: `{"model":"gpt-4o","stream":1}`, wantStream: false},
			{name: "string true in json is not stream", body: `{"model":"gpt-4o","stream":"true"}`, wantStream: false},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(tc.body))
				c.Request.Header.Set("Content-Type", "application/json")

				req, shouldSelect, err := getModelRequest(c)
				require.NoError(t, err)
				assert.True(t, shouldSelect)
				assert.Equal(t, "gpt-4o", req.Model)
				assert.Equal(t, tc.wantStream, req.IsStream(c))
			})
		}
	})

	t.Run("multipart without boundary falls back to json without failing on bool stream", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", bytes.NewBufferString(`{"model":"gpt-image-1","stream":true}`))
		c.Request.Header.Set("Content-Type", "multipart/form-data")

		req, shouldSelect, err := getModelRequest(c)
		require.NoError(t, err)
		assert.True(t, shouldSelect)
		assert.Equal(t, "gpt-image-1", req.Model)
		assert.True(t, req.IsStream(c))
	})

	t.Run("multipart images edits parses stream flag", func(t *testing.T) {
		body, contentType := makeMultipartBody(t, map[string]string{
			"model":  "gpt-image-1",
			"stream": "true",
		})
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", body)
		c.Request.Header.Set("Content-Type", contentType)

		req, shouldSelect, err := getModelRequest(c)
		require.NoError(t, err)
		assert.True(t, shouldSelect)
		assert.Equal(t, "gpt-image-1", req.Model)
		assert.True(t, req.IsStream(c))
	})

	t.Run("audio transcription and translation preserve stream_format when model is omitted", func(t *testing.T) {
		for _, path := range []string{"/v1/audio/transcriptions", "/v1/audio/translations"} {
			t.Run(path, func(t *testing.T) {
				body, contentType := makeMultipartBody(t, map[string]string{
					"stream_format": "sse",
				})
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, path, body)
				c.Request.Header.Set("Content-Type", contentType)

				req, shouldSelect, err := getModelRequest(c)
				require.NoError(t, err)
				assert.True(t, shouldSelect)
				assert.Equal(t, "whisper-1", req.Model)
				assert.True(t, req.IsStream(c))
			})
		}
	})
}
