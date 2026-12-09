package model

import (
	"context"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

const (
	QuotaAdjustmentActionAdd      = "user.quota_add"
	QuotaAdjustmentActionSubtract = "user.quota_subtract"
	QuotaAdjustmentActionOverride = "user.quota_override"
)

var (
	ErrInvalidQuotaAdjustmentRange  = errors.New("start_timestamp must not be after end_timestamp")
	ErrInvalidQuotaAdjustmentAction = errors.New("invalid quota adjustment action")
)

type QuotaAdjustmentQuery struct {
	UserID         int    `form:"user_id" binding:"gte=0"`
	Username       string `form:"username" binding:"max=128"`
	StartTimestamp int64  `form:"start_timestamp" binding:"gte=0"`
	EndTimestamp   int64  `form:"end_timestamp" binding:"gte=0"`
	Action         string `form:"action" binding:"max=64"`
	AdminUsername  string `form:"admin_username" binding:"max=128"`
}

type QuotaAdjustmentItem struct {
	ID            int    `json:"id"`
	CreatedAt     int64  `json:"created_at"`
	UserID        int    `json:"user_id"`
	Username      string `json:"username"`
	Action        string `json:"action"`
	DeltaQuota    int64  `json:"delta_quota"`
	FromQuota     *int64 `json:"from_quota,omitempty"`
	ToQuota       *int64 `json:"to_quota,omitempty"`
	AdminID       int    `json:"admin_id,omitempty"`
	AdminUsername string `json:"admin_username,omitempty"`
	AdminRole     int    `json:"admin_role,omitempty"`
	AuthMethod    string `json:"auth_method,omitempty"`
	IP            string `json:"ip,omitempty"`
	RawContent    string `json:"raw_content"`
}

type QuotaAdjustmentSummary struct {
	TotalAddedQuota      int64 `json:"total_added_quota"`
	AddCount             int   `json:"add_count"`
	TotalSubtractedQuota int64 `json:"total_subtracted_quota"`
	SubtractCount        int   `json:"subtract_count"`
	OverrideNetQuota     int64 `json:"override_net_quota"`
	OverrideCount        int   `json:"override_count"`
	NetQuota             int64 `json:"net_quota"`
	TotalCount           int   `json:"total_count"`
	OperatorCount        int   `json:"operator_count,omitempty"`
}

type QuotaAdjustmentResult struct {
	Items     []QuotaAdjustmentItem  `json:"items"`
	Summary   QuotaAdjustmentSummary `json:"summary"`
	Operators []string               `json:"operators,omitempty"`
}

func isValidQuotaAdjustmentAction(action string) bool {
	return action == QuotaAdjustmentActionAdd ||
		action == QuotaAdjustmentActionSubtract ||
		action == QuotaAdjustmentActionOverride
}

func GetQuotaAdjustments(ctx context.Context, query QuotaAdjustmentQuery, includeAdminInfo bool) (*QuotaAdjustmentResult, error) {
	if query.StartTimestamp > 0 && query.EndTimestamp > 0 && query.StartTimestamp > query.EndTimestamp {
		return nil, ErrInvalidQuotaAdjustmentRange
	}
	actionFilter := strings.TrimSpace(query.Action)
	if actionFilter != "" && !isValidQuotaAdjustmentAction(actionFilter) {
		return nil, ErrInvalidQuotaAdjustmentAction
	}

	tx := LOG_DB.WithContext(ctx).Model(&Log{}).Where("type = ?", LogTypeManage)
	if query.UserID > 0 {
		tx = tx.Where("user_id = ?", query.UserID)
	}
	if username := strings.TrimSpace(query.Username); username != "" && query.UserID == 0 {
		tx = tx.Where("username = ?", username)
	}
	if query.StartTimestamp > 0 {
		tx = tx.Where("created_at >= ?", query.StartTimestamp)
	}
	if query.EndTimestamp > 0 {
		tx = tx.Where("created_at <= ?", query.EndTimestamp)
	}

	order := "created_at desc, id desc"
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		order = clickHouseLogOrder("")
	}

	var logs []*Log
	if err := tx.Select("id, user_id, created_at, content, username, ip, other").Order(order).Find(&logs).Error; err != nil {
		return nil, err
	}
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		assignDisplayLogIds(logs, 0)
	}

	adminFilter := strings.TrimSpace(query.AdminUsername)
	result := &QuotaAdjustmentResult{
		Items: make([]QuotaAdjustmentItem, 0),
	}
	allOperators := make(map[string]struct{})
	matchedOperators := make(map[string]struct{})

	for _, entry := range logs {
		item, ok := parseQuotaAdjustmentLog(entry, includeAdminInfo)
		if !ok {
			continue
		}
		if includeAdminInfo && item.AdminUsername != "" {
			allOperators[item.AdminUsername] = struct{}{}
		}
		if actionFilter != "" && item.Action != actionFilter {
			continue
		}
		if includeAdminInfo && adminFilter != "" && item.AdminUsername != adminFilter {
			continue
		}

		result.Items = append(result.Items, item)
		result.Summary.TotalCount++
		result.Summary.NetQuota += item.DeltaQuota
		switch item.Action {
		case QuotaAdjustmentActionAdd:
			result.Summary.TotalAddedQuota += item.DeltaQuota
			result.Summary.AddCount++
		case QuotaAdjustmentActionSubtract:
			if item.DeltaQuota < 0 {
				result.Summary.TotalSubtractedQuota += -item.DeltaQuota
			} else {
				result.Summary.TotalSubtractedQuota += item.DeltaQuota
			}
			result.Summary.SubtractCount++
		case QuotaAdjustmentActionOverride:
			result.Summary.OverrideNetQuota += item.DeltaQuota
			result.Summary.OverrideCount++
		}
		if includeAdminInfo && item.AdminUsername != "" {
			matchedOperators[item.AdminUsername] = struct{}{}
		}
	}

	if includeAdminInfo {
		result.Summary.OperatorCount = len(matchedOperators)
		if len(allOperators) > 0 {
			operators := make([]string, 0, len(allOperators))
			for name := range allOperators {
				operators = append(operators, name)
			}
			sort.Strings(operators)
			result.Operators = operators
		}
	}

	return result, nil
}

func parseQuotaAdjustmentLog(entry *Log, includeAdminInfo bool) (QuotaAdjustmentItem, bool) {
	if entry == nil {
		return QuotaAdjustmentItem{}, false
	}

	otherMap, _ := common.StrToMap(entry.Other)
	var action string
	var params map[string]interface{}
	if opMap, ok := otherMap["op"].(map[string]interface{}); ok {
		action, _ = opMap["action"].(string)
		params, _ = opMap["params"].(map[string]interface{})
	}

	var (
		deltaQuota int64
		fromQuota  *int64
		toQuota    *int64
		parsed     bool
	)

	if isValidQuotaAdjustmentAction(action) {
		deltaQuota, fromQuota, toQuota, parsed = extractQuotaAdjustmentAmounts(action, params)
	} else {
		action, deltaQuota, fromQuota, toQuota, parsed = parseLegacyQuotaContent(entry.Content)
	}
	if !parsed {
		return QuotaAdjustmentItem{}, false
	}

	item := QuotaAdjustmentItem{
		ID:         entry.Id,
		CreatedAt:  entry.CreatedAt,
		UserID:     entry.UserId,
		Username:   entry.Username,
		Action:     action,
		DeltaQuota: deltaQuota,
		FromQuota:  fromQuota,
		ToQuota:    toQuota,
		RawContent: entry.Content,
	}

	if includeAdminInfo {
		item.IP = entry.Ip
		if adminMap, ok := otherMap["admin_info"].(map[string]interface{}); ok {
			if v, ok := toInt64(adminMap["admin_id"]); ok {
				item.AdminID = int(v)
			}
			item.AdminUsername, _ = adminMap["admin_username"].(string)
			if v, ok := toInt64(adminMap["admin_role"]); ok {
				item.AdminRole = int(v)
			}
			item.AuthMethod, _ = adminMap["auth_method"].(string)
		}
	}

	return item, true
}

func extractQuotaAdjustmentAmounts(action string, params map[string]interface{}) (int64, *int64, *int64, bool) {
	if len(params) == 0 {
		return 0, nil, nil, false
	}

	switch action {
	case QuotaAdjustmentActionAdd:
		if raw, ok := toInt64(params["delta_quota"]); ok {
			return raw, nil, nil, true
		}
		if text, ok := params["quota"].(string); ok {
			if units, ok := parseFormattedQuotaToUnits(text); ok {
				return units, nil, nil, true
			}
		}
		return 0, nil, nil, false

	case QuotaAdjustmentActionSubtract:
		if raw, ok := toInt64(params["delta_quota"]); ok {
			if raw > 0 {
				raw = -raw
			}
			return raw, nil, nil, true
		}
		if text, ok := params["quota"].(string); ok {
			if units, ok := parseFormattedQuotaToUnits(text); ok {
				return -units, nil, nil, true
			}
		}
		return 0, nil, nil, false

	case QuotaAdjustmentActionOverride:
		var fromVal, toVal int64
		var hasFrom, hasTo bool
		if raw, ok := toInt64(params["from_quota"]); ok {
			fromVal, hasFrom = raw, true
		} else if text, ok := params["from"].(string); ok {
			fromVal, hasFrom = parseFormattedQuotaToUnits(text)
		}
		if raw, ok := toInt64(params["to_quota"]); ok {
			toVal, hasTo = raw, true
		} else if text, ok := params["to"].(string); ok {
			toVal, hasTo = parseFormattedQuotaToUnits(text)
		}
		if hasFrom && hasTo {
			delta := toVal - fromVal
			if rawDelta, ok := toInt64(params["delta_quota"]); ok {
				delta = rawDelta
			}
			return delta, &fromVal, &toVal, true
		}
		if rawDelta, ok := toInt64(params["delta_quota"]); ok {
			return rawDelta, nil, nil, true
		}
		return 0, nil, nil, false
	}

	return 0, nil, nil, false
}

func parseLegacyQuotaContent(content string) (string, int64, *int64, *int64, bool) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return "", 0, nil, nil, false
	}

	for _, prefix := range []string{"Increased user quota by ", "增加用户额度 "} {
		if strings.HasPrefix(trimmed, prefix) {
			if units, ok := parseFormattedQuotaToUnits(strings.TrimPrefix(trimmed, prefix)); ok {
				return QuotaAdjustmentActionAdd, units, nil, nil, true
			}
		}
	}
	for _, prefix := range []string{"Decreased user quota by ", "减少用户额度 "} {
		if strings.HasPrefix(trimmed, prefix) {
			if units, ok := parseFormattedQuotaToUnits(strings.TrimPrefix(trimmed, prefix)); ok {
				return QuotaAdjustmentActionSubtract, -units, nil, nil, true
			}
		}
	}
	if strings.HasPrefix(trimmed, "Overrode user quota from ") {
		rest := strings.TrimPrefix(trimmed, "Overrode user quota from ")
		parts := strings.SplitN(rest, " to ", 2)
		if len(parts) == 2 {
			fromUnits, okFrom := parseFormattedQuotaToUnits(parts[0])
			toUnits, okTo := parseFormattedQuotaToUnits(parts[1])
			if okFrom && okTo {
				return QuotaAdjustmentActionOverride, toUnits - fromUnits, &fromUnits, &toUnits, true
			}
		}
	}

	return "", 0, nil, nil, false
}

func toInt64(v interface{}) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		return int64(math.Round(n)), true
	default:
		return 0, false
	}
}

// parseFormattedQuotaToUnits parses a string produced by logger.LogQuota /
// logger.FormatQuota (e.g. "¥2000.000000 额度", "＄4.000000 额度", "500000 点额度")
// back into internal quota units (common.QuotaPerUnit per USD).
func parseFormattedQuotaToUnits(raw string) (int64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}

	if strings.HasSuffix(s, "点额度") {
		numStr := strings.TrimSpace(strings.TrimSuffix(s, "点额度"))
		units, err := strconv.ParseInt(numStr, 10, 64)
		if err != nil {
			return 0, false
		}
		return units, true
	}

	s = strings.TrimSpace(strings.TrimSuffix(s, "额度"))
	quotaPerUnit := common.QuotaPerUnit
	if quotaPerUnit <= 0 {
		quotaPerUnit = 500000
	}

	// USD: "$" or fullwidth "＄"
	for _, prefix := range []string{"$", "＄"} {
		if strings.HasPrefix(s, prefix) {
			val, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(s, prefix)), 64)
			if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
				return 0, false
			}
			return int64(math.Round(val * quotaPerUnit)), true
		}
	}

	// CNY: "¥" or "￥"
	for _, prefix := range []string{"¥", "￥"} {
		if strings.HasPrefix(s, prefix) {
			val, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(s, prefix)), 64)
			if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
				return 0, false
			}
			rate := operation_setting.USDExchangeRate
			if rate <= 0 {
				rate = 1
			}
			return int64(math.Round((val / rate) * quotaPerUnit)), true
		}
	}

	// Custom currency symbol
	general := operation_setting.GetGeneralSetting()
	customSymbols := []string{"¤"}
	if general.CustomCurrencySymbol != "" && general.CustomCurrencySymbol != "¤" {
		customSymbols = append([]string{general.CustomCurrencySymbol}, customSymbols...)
	}
	for _, prefix := range customSymbols {
		if strings.HasPrefix(s, prefix) {
			val, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(s, prefix)), 64)
			if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
				return 0, false
			}
			rate := general.CustomCurrencyExchangeRate
			if rate <= 0 {
				rate = 1
			}
			return int64(math.Round((val / rate) * quotaPerUnit)), true
		}
	}

	// Fallback plain integer tokens
	if units, err := strconv.ParseInt(s, 10, 64); err == nil {
		return units, true
	}

	return 0, false
}
