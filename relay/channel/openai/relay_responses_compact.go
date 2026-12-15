package openai

import (
	"bytes"
	"io"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
)

func OaiResponsesCompactionHandler(c *gin.Context, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	return OaiResponsesCompactionHandlerWithInfo(c, nil, resp)
}

func OaiResponsesCompactionHandlerWithInfo(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}

	var compactResp dto.OpenAIResponsesCompactionResponse
	if err := decodeResponsesPayload(responseBody, &compactResp); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}
	if apiErr := responsesObjectError(common.JsonRawMessageToString(compactResp.Status), compactResp.GetOpenAIError(), resp.StatusCode); apiErr != nil {
		return nil, apiErr
	}

	if err := service.IOCopyBytesGracefully(c, resp, responseBody); err != nil {
		return compactResp.Usage.ToUsage(), responsesWriteError(c, err)
	}

	outputText := ""
	if !compactResp.Usage.HasCounts() {
		trimmed := bytes.TrimSpace(compactResp.Output)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) && !bytes.Equal(trimmed, []byte("[]")) {
			outputText = string(trimmed)
		}
	}
	return resolveResponsesUsage(c, info, compactResp.Usage, outputText), nil
}
