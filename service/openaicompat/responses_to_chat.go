package openaicompat

import (
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/tidwall/gjson"
)

func ResponsesResponseToChatCompletionsResponse(resp *dto.OpenAIResponsesResponse, id string) (*dto.OpenAITextResponse, *dto.Usage, error) {
	if resp == nil {
		return nil, nil, errors.New("response is nil")
	}

	text := ExtractOutputTextFromResponses(resp)

	usage := resp.Usage.ToUsage()
	created := resp.CreatedAt

	var refusal strings.Builder
	var toolCalls []dto.ToolCallResponse
	if len(resp.Output) > 0 {
		for _, out := range resp.Output {
			if out.Type == "message" && (out.Role == "" || out.Role == "assistant") {
				for _, part := range out.Content {
					if part.Type == "refusal" {
						refusal.WriteString(part.Refusal)
					}
				}
			}
			if out.Type != "function_call" && out.Type != "custom_tool_call" {
				continue
			}
			name := strings.TrimSpace(out.Name)
			callId := strings.TrimSpace(out.CallId)
			if callId == "" {
				callId = strings.TrimSpace(out.ID)
			}
			if name == "" || callId == "" {
				if resp.IncompleteReason() != "" {
					continue
				}
				return nil, nil, errors.New("missing Responses tool name or ID")
			}
			if out.Type == "custom_tool_call" {
				toolCalls = append(toolCalls, dto.ToolCallResponse{ID: callId, Type: dto.CustomType, Custom: &dto.CustomToolCall{Name: name, Input: common.JsonRawMessageToString(out.Input)}})
				continue
			}
			args := out.ArgumentsString()
			if args != "" && !gjson.Valid(args) {
				if reason := resp.IncompleteReason(); reason == "max_output_tokens" || reason == "content_filter" {
					continue
				}
				return nil, nil, errors.New("invalid Responses function arguments")
			}
			toolCalls = append(toolCalls, dto.ToolCallResponse{
				ID:   callId,
				Type: "function",
				Function: dto.FunctionResponse{
					Name:      name,
					Arguments: args,
				},
			})
		}
	}

	finishReason := resp.ChatFinishReason(len(toolCalls) > 0)

	msg := dto.Message{
		Role:    "assistant",
		Content: text,
	}
	if refusal.Len() > 0 {
		text := refusal.String()
		msg.Refusal = &text
	}
	if len(toolCalls) > 0 {
		msg.SetToolCalls(toolCalls)
	}

	out := &dto.OpenAITextResponse{
		Id:      id,
		Object:  "chat.completion",
		Created: created,
		Model:   resp.Model,
		Choices: []dto.OpenAITextResponseChoice{
			{
				Index:        0,
				Message:      msg,
				FinishReason: finishReason,
			},
		},
		Usage: *usage,
	}

	return out, usage, nil
}

func ExtractOutputTextFromResponses(resp *dto.OpenAIResponsesResponse) string {
	if resp == nil || len(resp.Output) == 0 {
		return ""
	}

	var sb strings.Builder

	// Prefer assistant message outputs.
	for _, out := range resp.Output {
		if out.Type != "message" {
			continue
		}
		if out.Role != "" && out.Role != "assistant" {
			continue
		}
		for _, c := range out.Content {
			if c.Type == "output_text" && c.Text != "" {
				sb.WriteString(c.Text)
			}
		}
	}
	if sb.Len() > 0 {
		return sb.String()
	}
	for _, out := range resp.Output {
		for _, c := range out.Content {
			if c.Text != "" {
				sb.WriteString(c.Text)
			}
		}
	}
	return sb.String()
}
