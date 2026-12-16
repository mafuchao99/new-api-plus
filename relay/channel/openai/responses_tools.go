package openai

import (
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

// A delta may identify an item before its call_id or even its name is known.
// Never expose a provisional item_id as a second Chat tool call.
type responsesCall struct {
	id, itemID, name, kind string
	args                   strings.Builder
	index, sent            int
	started, complete      bool
}

type responsesCalls struct {
	ordered         []*responsesCall
	byID, byItem    map[string]*responsesCall
	byIndex         map[int]*responsesCall
	onInputMismatch func(eventType, kind string, index int, received, snapshot string)
}

// observe reconciles a delta or a full snapshot. A snapshot can supply a missing
// suffix, but it cannot correct bytes that have already reached the client.
func (cs *responsesCalls) observe(e *dto.ResponsesStreamResponse) (*responsesCall, error) {
	var kind, id, name, full, delta string
	itemID := e.ItemID
	idx := e.OutputIndex
	var done, explicitEmptyInput bool
	switch e.Type {
	case dto.ResponsesOutputTypeItemAdded, dto.ResponsesOutputTypeItemDone:
		item := e.Item
		if item == nil || (item.Type != "function_call" && item.Type != "custom_tool_call") {
			return nil, nil
		}
		kind, id, name = item.Type, item.CallId, item.Name
		if item.ID != "" {
			itemID = item.ID
		}
		done = e.Type == dto.ResponsesOutputTypeItemDone
		if kind == "function_call" {
			full = item.ArgumentsString()
		} else {
			full = common.JsonRawMessageToString(item.Input)
			explicitEmptyInput = done && string(item.Input) == `""`
		}
	case "response.function_call_arguments.delta", "response.function_call_arguments.done":
		kind = "function_call"
		done = strings.HasSuffix(e.Type, ".done")
		if done {
			full = dto.ResponsesArgumentsString(e.Arguments)
		} else {
			delta = e.Delta
		}
	case "response.custom_tool_call_input.delta", "response.custom_tool_call_input.done":
		kind = "custom_tool_call"
		done = strings.HasSuffix(e.Type, ".done")
		if done {
			full = common.JsonRawMessageToString(e.Input)
			explicitEmptyInput = string(e.Input) == `""`
		} else {
			delta = e.Delta
		}
	default:
		return nil, nil
	}
	if cs.byID == nil {
		cs.byID = make(map[string]*responsesCall)
		cs.byItem = make(map[string]*responsesCall)
		cs.byIndex = make(map[int]*responsesCall)
	}
	call := cs.byID[id]
	if other := cs.byItem[itemID]; other != nil {
		if call != nil && other != call {
			return nil, fmt.Errorf("conflicting Responses tool item and call IDs")
		}
		call = other
	}
	if idx != nil {
		if other := cs.byIndex[*idx]; other != nil {
			if call != nil && call != other {
				return nil, fmt.Errorf("conflicting Responses tool output index")
			}
			call = other
		}
	}
	if call == nil {
		call = &responsesCall{kind: kind, index: len(cs.ordered)}
		cs.ordered = append(cs.ordered, call)
	}
	if kind != call.kind ||
		(call.id != "" && id != "" && id != call.id) ||
		(call.itemID != "" && itemID != "" && itemID != call.itemID) ||
		(call.name != "" && name != "" && name != call.name) {
		return nil, fmt.Errorf("conflicting Responses tool identity at index %d", call.index)
	}
	if id != "" {
		call.id = id
		cs.byID[id] = call
	}
	if itemID != "" {
		call.itemID = itemID
		cs.byItem[itemID] = call
	}
	if idx != nil {
		cs.byIndex[*idx] = call
	}
	if name != "" {
		call.name = name
	}
	if delta != "" {
		if call.complete {
			return nil, fmt.Errorf("Responses tool delta after completion at index %d", call.index)
		}
		call.args.WriteString(delta)
	}
	if full != "" || explicitEmptyInput {
		received := call.args.String()
		if !strings.HasPrefix(full, received) {
			// A duplicate arguments.done is not allowed to replace a confirmed value.
			if call.complete && e.Type == "response.function_call_arguments.done" {
				return call, nil
			}
			// Upstream Responses custom_tool_call snapshots commonly trim trailing whitespace
			// (such as trailing newlines) that appeared in streamed deltas.
			if call.kind == "custom_tool_call" && full != "" && strings.HasPrefix(received, full) && strings.TrimSpace(received[len(full):]) == "" {
				if call.sent <= len(full) {
					call.args.Reset()
					call.args.WriteString(full)
				}
			} else {
				if cs.onInputMismatch == nil {
					return nil, fmt.Errorf("Responses tool input mismatch at index %d (received %d bytes, snapshot %d bytes)", call.index, len(received), len(full))
				}
				cs.onInputMismatch(e.Type, call.kind, call.index, received, full)
				call.args.Reset()
				call.args.WriteString(full)
			}
		} else {
			call.args.WriteString(full[len(received):])
		}
	}
	if done {
		call.complete = true
	}
	return call, nil
}

func (cs *responsesCalls) observeOutput(output []dto.ResponsesOutput) error {
	for i := range output {
		item := &output[i]
		// Some gateways put only the tools in the terminal output, so that
		// its array positions need not match the original output_index.
		event := dto.ResponsesStreamResponse{Type: dto.ResponsesOutputTypeItemDone, Item: item}
		if cs.byID[item.CallId] == nil && cs.byItem[item.ID] == nil {
			event.OutputIndex = &i
		}
		_, err := cs.observe(&event)
		if err != nil {
			return err
		}
	}
	return nil
}

func (cs *responsesCalls) usageText(text string) string {
	if len(cs.ordered) == 0 {
		return text
	}
	var b strings.Builder
	b.WriteString(text)
	for _, call := range cs.ordered {
		b.WriteString(call.name)
		b.WriteString(call.args.String())
	}
	return b.String()
}

func formatResponsesToolInputMismatch(eventType, kind string, index int, received, snapshot string) string {
	limit := min(len(received), len(snapshot))
	diffAt := 0
	for diffAt < limit && received[diffAt] == snapshot[diffAt] {
		diffAt++
	}
	recWin := received[max(0, diffAt-4):min(len(received), diffAt+4)]
	snapWin := snapshot[max(0, diffAt-4):min(len(snapshot), diffAt+4)]

	wsEqual := true
	for i, j := 0, 0; ; i, j = i+1, j+1 {
		for i < len(received) && (received[i] == ' ' || received[i] == '\t' || received[i] == '\r' || received[i] == '\n') {
			i++
		}
		for j < len(snapshot) && (snapshot[j] == ' ' || snapshot[j] == '\t' || snapshot[j] == '\r' || snapshot[j] == '\n') {
			j++
		}
		if i == len(received) || j == len(snapshot) {
			wsEqual = i == len(received) && j == len(snapshot)
			break
		}
		if received[i] != snapshot[j] {
			wsEqual = false
			break
		}
	}

	return fmt.Sprintf(
		"Responses tool input mismatch (passthrough): event=%s kind=%s index=%d received=%d snapshot=%d diff=%+d diff_at=%d trim_equal=%t ws_equal=%t snapshot_prefix=%t snapshot_suffix=%t rec_win=%q (%s) snap_win=%q (%s)",
		eventType, kind, index, len(received), len(snapshot), len(received)-len(snapshot), diffAt,
		strings.TrimSpace(received) == strings.TrimSpace(snapshot),
		wsEqual,
		strings.HasPrefix(received, snapshot),
		strings.HasSuffix(received, snapshot),
		recWin, hex.EncodeToString([]byte(recWin)),
		snapWin, hex.EncodeToString([]byte(snapWin)),
	)
}

func responsesStreamEndError(info *relaycommon.RelayInfo, terminal bool) *types.NewAPIError {
	status := info.StreamStatus
	if status != nil && status.EndReason == relaycommon.StreamEndReasonClientGone && !status.HasErrors() {
		return nil
	}
	if status.IsNormalEnd() && !status.HasErrors() && (terminal || (status.EndReason == relaycommon.StreamEndReasonDone && info.ReceivedResponseCount == 0)) {
		return nil
	}
	return types.NewOpenAIError(fmt.Errorf("Responses stream interrupted (reason=%s, terminal=%t)", status.EndReason, terminal), types.ErrorCodeBadResponse, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
}

// Once a frame was written, never retry or append a regular HTTP JSON error.
func failResponsesStream(c *gin.Context, format types.RelayFormat, err *types.NewAPIError) {
	if !c.Writer.Written() || common.GetContextKeyBool(c, constant.ContextKeyStreamErrorSent) {
		return
	}
	types.ErrOptionWithSkipRetry()(err)
	common.SetContextKey(c, constant.ContextKeyStreamErrorSent, true)
	switch format {
	case types.RelayFormatClaude:
		_ = helper.ClaudeData(c, dto.ClaudeResponse{Type: "error", Error: err.ToClaudeError()})
	case types.RelayFormatOpenAIResponses:
		payload := err.ToOpenAIError()
		data, _ := common.Marshal(gin.H{"type": "error", "message": payload.Message, "code": payload.Code, "param": payload.Param})
		_ = helper.ResponseChunkData(c, dto.ResponsesStreamResponse{Type: "error"}, string(data))
	default:
		_ = helper.ObjectData(c, gin.H{"error": err.ToOpenAIError()})
	}
}

func responsesWriteError(c *gin.Context, err error) *types.NewAPIError {
	common.SetContextKey(c, constant.ContextKeyStreamErrorSent, true)
	return types.NewOpenAIError(fmt.Errorf("writing Responses response: %w", err), types.ErrorCodeBadResponse, http.StatusInternalServerError, types.ErrOptionWithSkipRetry())
}
