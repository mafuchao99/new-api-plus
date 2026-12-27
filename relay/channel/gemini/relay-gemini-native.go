package gemini

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func GeminiTextGenerationHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	// 读取响应体
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	logger.LogDebug(c, "Gemini native response body: %s", responseBody)

	// 解析为 Gemini 原生响应格式
	var geminiResponse dto.GeminiChatResponse
	err = common.Unmarshal(responseBody, &geminiResponse)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	if len(geminiResponse.Candidates) == 0 && geminiResponse.PromptFeedback != nil && geminiResponse.PromptFeedback.BlockReason != nil {
		common.SetContextKey(c, constant.ContextKeyAdminRejectReason, fmt.Sprintf("gemini_block_reason=%s", *geminiResponse.PromptFeedback.BlockReason))
	}

	// 计算使用量（基于 UsageMetadata）
	usage := buildUsageFromGeminiMetadata(geminiResponse.UsageMetadata, info.GetEstimatePromptTokens())

	service.IOCopyBytesGracefully(c, resp, responseBody)

	return &usage, nil
}

func NativeGeminiEmbeddingHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	logger.LogDebug(c, "Gemini native embedding response body: %s", responseBody)

	usage := service.ResponseText2Usage(c, "", info.UpstreamModelName, info.GetEstimatePromptTokens())

	if info.IsGeminiBatchEmbedding {
		var geminiResponse dto.GeminiBatchEmbeddingResponse
		err = common.Unmarshal(responseBody, &geminiResponse)
		if err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
		}
	} else {
		var geminiResponse dto.GeminiEmbeddingResponse
		err = common.Unmarshal(responseBody, &geminiResponse)
		if err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
		}
	}

	service.IOCopyBytesGracefully(c, resp, responseBody)

	return usage, nil
}

func GeminiTextGenerationStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	helper.SetEventStreamHeaders(c)

	return geminiStreamHandler(c, info, resp, func(data string, geminiResponse *dto.GeminiChatResponse) bool {
		err := helper.StringData(c, data)
		if err != nil {
			logger.LogError(c, "failed to write stream data: "+err.Error())
			return false
		}
		info.SendResponseCount++
		return true
	})
}

func NativeGeminiDecisionsHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	if common.DebugEnabled {
		const maxDebugBytes = 1024
		preview := responseBody
		suffix := ""
		if len(preview) > maxDebugBytes {
			preview = preview[:maxDebugBytes]
			suffix = "...(truncated)"
		}
		logger.LogDebug(c, "Gemini native decisions response body: %s%s", string(preview), suffix)
	}

	trimmedBody := bytes.TrimSpace(responseBody)
	if len(trimmedBody) == 0 || trimmedBody[0] != '{' || !gjson.ValidBytes(trimmedBody) {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid decisions response envelope"), types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}

	var decisionsResponse dto.GeminiDecisionsResponse
	if err := common.Unmarshal(trimmedBody, &decisionsResponse); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}

	errTrimmed := bytes.TrimSpace(decisionsResponse.Error)
	if len(errTrimmed) > 0 && !bytes.Equal(errTrimmed, []byte("null")) {
		return nil, types.NewOpenAIError(fmt.Errorf("upstream returned error payload: %s", common.LocalLogPreview(string(errTrimmed))), types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}

	answersRes := gjson.GetBytes(trimmedBody, "answers")
	hasNonEmptyAnswers := answersRes.Exists() && answersRes.IsObject() && len(answersRes.Map()) > 0
	promptFeedback := decisionsResponse.PromptFeedbackSnake
	if promptFeedback == nil {
		promptFeedback = decisionsResponse.PromptFeedback
	}
	if blockReason := promptFeedback.GetBlockReason(); blockReason != "" {
		common.SetContextKey(c, constant.ContextKeyAdminRejectReason, fmt.Sprintf("gemini_block_reason=%s", blockReason))
	}
	if !hasNonEmptyAnswers && !promptFeedback.IsMeaningful() {
		return nil, types.NewOpenAIError(fmt.Errorf("decisions response missing answers payload"), types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}

	intVal := func(p *int) int {
		if p == nil {
			return 0
		}
		return *p
	}

	var usage dto.Usage
	switch {
	case decisionsResponse.Usage.HasCounts():
		u := decisionsResponse.Usage
		completionTokens := intVal(u.TotalOutputTokens)
		if completionTokens < 0 {
			completionTokens = 0
		}

		modalitySum := 0
		hasModalityBreakdown := false
		for _, detail := range u.InputTokensByModality {
			if detail.Tokens <= 0 {
				continue
			}
			hasModalityBreakdown = true
			modalitySum += detail.Tokens
			switch strings.ToLower(strings.TrimSpace(detail.Modality)) {
			case "audio":
				usage.PromptTokensDetails.AudioTokens += detail.Tokens
			case "image":
				usage.PromptTokensDetails.ImageTokens += detail.Tokens
			case "text":
				usage.PromptTokensDetails.TextTokens += detail.Tokens
			}
		}

		hasExplicitAggregate := u.TotalInputTokens != nil || u.InitialInputTokens != nil || u.TotalTokens != nil
		promptTokens := intVal(u.TotalInputTokens)
		if promptTokens <= 0 && intVal(u.InitialInputTokens) > 0 {
			promptTokens = intVal(u.InitialInputTokens)
		}
		if promptTokens <= 0 && intVal(u.TotalTokens) > 0 {
			if derived := intVal(u.TotalTokens) - completionTokens; derived > 0 {
				promptTokens = derived
			}
		}
		if !hasExplicitAggregate && promptTokens <= 0 && modalitySum > 0 {
			promptTokens = modalitySum
		}
		totalTokens := intVal(u.TotalTokens)
		if totalTokens <= 0 {
			totalTokens = promptTokens + completionTokens
		}
		cachedModalitySum := 0
		cachedImageTokens := 0
		cachedAudioTokens := 0
		for _, detail := range u.CachedTokensByModality {
			if detail.Tokens <= 0 {
				continue
			}
			cachedModalitySum += detail.Tokens
			switch strings.ToLower(strings.TrimSpace(detail.Modality)) {
			case "image":
				cachedImageTokens += detail.Tokens
			case "audio":
				cachedAudioTokens += detail.Tokens
			}
		}
		cachedTokens := intVal(u.TotalCachedTokens)
		if u.TotalCachedTokens == nil && cachedModalitySum > 0 {
			cachedTokens = cachedModalitySum
		}
		if cachedTokens < 0 {
			cachedTokens = 0
		}
		if cachedTokens > promptTokens {
			cachedTokens = promptTokens
		}
		usage.PromptTokens = promptTokens
		usage.CompletionTokens = completionTokens
		usage.TotalTokens = totalTokens
		usage.PromptTokensDetails.CachedTokens = cachedTokens

		// Deduct explicit cached modality tokens and unconditionally clamp
		// modality details to the remaining uncached prompt token budget so
		// neither cached overlap nor explicit-zero totals can overcharge.
		if cachedTokens > 0 {
			if cachedImageTokens > 0 {
				usage.PromptTokensDetails.ImageTokens = max(0, usage.PromptTokensDetails.ImageTokens-cachedImageTokens)
			}
			if cachedAudioTokens > 0 {
				usage.PromptTokensDetails.AudioTokens = max(0, usage.PromptTokensDetails.AudioTokens-cachedAudioTokens)
			}
		}
		maxUncached := max(0, promptTokens-cachedTokens)
		if usage.PromptTokensDetails.ImageTokens > maxUncached {
			usage.PromptTokensDetails.ImageTokens = maxUncached
		}
		remainingUncached := max(0, maxUncached-usage.PromptTokensDetails.ImageTokens)
		if usage.PromptTokensDetails.AudioTokens > remainingUncached {
			usage.PromptTokensDetails.AudioTokens = remainingUncached
		}
		if usage.PromptTokensDetails.TextTokens > maxUncached {
			usage.PromptTokensDetails.TextTokens = maxUncached
		}
		if usage.PromptTokens > 0 && !hasModalityBreakdown &&
			usage.PromptTokensDetails.TextTokens == 0 &&
			usage.PromptTokensDetails.AudioTokens == 0 &&
			usage.PromptTokensDetails.ImageTokens == 0 {
			usage.PromptTokensDetails.TextTokens = usage.PromptTokens
		}
	case decisionsResponse.UsageMetadata.HasCounts():
		m := decisionsResponse.UsageMetadata
		completionTokens := intVal(m.CandidatesTokenCount) + intVal(m.ThoughtsTokenCount)
		if completionTokens < 0 {
			completionTokens = 0
		}

		modalitySum := 0
		hasModalityBreakdown := false
		for _, detail := range m.PromptTokensDetails {
			if detail.TokenCount <= 0 {
				continue
			}
			hasModalityBreakdown = true
			modalitySum += detail.TokenCount
			switch strings.ToUpper(strings.TrimSpace(detail.Modality)) {
			case "AUDIO":
				usage.PromptTokensDetails.AudioTokens += detail.TokenCount
			case "IMAGE":
				usage.PromptTokensDetails.ImageTokens += detail.TokenCount
			case "TEXT":
				usage.PromptTokensDetails.TextTokens += detail.TokenCount
			}
		}
		for _, detail := range m.ToolUsePromptTokensDetails {
			if detail.TokenCount <= 0 {
				continue
			}
			hasModalityBreakdown = true
			modalitySum += detail.TokenCount
			switch strings.ToUpper(strings.TrimSpace(detail.Modality)) {
			case "AUDIO":
				usage.PromptTokensDetails.AudioTokens += detail.TokenCount
			case "IMAGE":
				usage.PromptTokensDetails.ImageTokens += detail.TokenCount
			case "TEXT":
				usage.PromptTokensDetails.TextTokens += detail.TokenCount
			}
		}

		hasExplicitAggregate := m.PromptTokenCount != nil || m.ToolUsePromptTokenCount != nil || m.TotalTokenCount != nil
		promptTokens := intVal(m.PromptTokenCount) + intVal(m.ToolUsePromptTokenCount)
		if promptTokens <= 0 && intVal(m.TotalTokenCount) > 0 {
			if derived := intVal(m.TotalTokenCount) - completionTokens; derived > 0 {
				promptTokens = derived
			}
		}
		if !hasExplicitAggregate && promptTokens <= 0 && modalitySum > 0 {
			promptTokens = modalitySum
		}
		totalTokens := intVal(m.TotalTokenCount)
		if totalTokens <= 0 {
			totalTokens = promptTokens + completionTokens
		}
		cachedModalitySum := 0
		cachedImageTokens := 0
		cachedAudioTokens := 0
		for _, detail := range m.CacheTokensDetails {
			if detail.TokenCount <= 0 {
				continue
			}
			cachedModalitySum += detail.TokenCount
			switch strings.ToUpper(strings.TrimSpace(detail.Modality)) {
			case "IMAGE":
				cachedImageTokens += detail.TokenCount
			case "AUDIO":
				cachedAudioTokens += detail.TokenCount
			}
		}
		cachedTokens := intVal(m.CachedContentTokenCount)
		if m.CachedContentTokenCount == nil && cachedModalitySum > 0 {
			cachedTokens = cachedModalitySum
		}
		if cachedTokens < 0 {
			cachedTokens = 0
		}
		if cachedTokens > promptTokens {
			cachedTokens = promptTokens
		}
		usage.PromptTokens = promptTokens
		usage.CompletionTokens = completionTokens
		usage.TotalTokens = totalTokens
		usage.PromptTokensDetails.CachedTokens = cachedTokens
		usage.CompletionTokenDetails.ReasoningTokens = intVal(m.ThoughtsTokenCount)

		if cachedTokens > 0 {
			if cachedImageTokens > 0 {
				usage.PromptTokensDetails.ImageTokens = max(0, usage.PromptTokensDetails.ImageTokens-cachedImageTokens)
			}
			if cachedAudioTokens > 0 {
				usage.PromptTokensDetails.AudioTokens = max(0, usage.PromptTokensDetails.AudioTokens-cachedAudioTokens)
			}
		}
		maxUncached := max(0, promptTokens-cachedTokens)
		if usage.PromptTokensDetails.ImageTokens > maxUncached {
			usage.PromptTokensDetails.ImageTokens = maxUncached
		}
		remainingUncached := max(0, maxUncached-usage.PromptTokensDetails.ImageTokens)
		if usage.PromptTokensDetails.AudioTokens > remainingUncached {
			usage.PromptTokensDetails.AudioTokens = remainingUncached
		}
		if usage.PromptTokensDetails.TextTokens > maxUncached {
			usage.PromptTokensDetails.TextTokens = maxUncached
		}
		if usage.PromptTokens > 0 && !hasModalityBreakdown &&
			usage.PromptTokensDetails.TextTokens == 0 &&
			usage.PromptTokensDetails.AudioTokens == 0 &&
			usage.PromptTokensDetails.ImageTokens == 0 {
			usage.PromptTokensDetails.TextTokens = usage.PromptTokens
		}
	case hasNonEmptyAnswers:
		// Only estimate or apply fixed-price minimum for responses that actually
		// evaluated decisions; answerless blocked responses without reported usage
		// stay at 0 so blocked prompts are not charged fabricated tokens.
		promptTokens := info.GetEstimatePromptTokens()
		if promptTokens <= 0 && info.Request != nil {
			if meta := info.Request.GetTokenCountMeta(); meta != nil && meta.CombineText != "" {
				promptTokens = service.CountTokenInput(meta.CombineText, info.OriginModelName)
			}
		}
		if promptTokens <= 0 && info.PriceData.UsePrice {
			promptTokens = 1
		}
		usage = dto.Usage{
			PromptTokens: promptTokens,
			TotalTokens:  promptTokens,
		}
		if promptTokens > 0 {
			usage.PromptTokensDetails.TextTokens = promptTokens
		}
	}

	service.IOCopyBytesGracefully(c, resp, responseBody)

	return &usage, nil
}
