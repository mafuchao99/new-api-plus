package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

// Resolve the original route slot first so an automatic override cannot capture
// a model that would otherwise use a different slot and billing policy.
func resolveRouteSwitchSelection(param *RetryParam, tokenId int, original model.EffectiveRouteLineSelection, lockedOnly bool, checkAuthorized func(model.RouteLine) bool) (*routeSwitchRequestSelection, []model.ChannelRouteBinding, error) {
	ctx, cancel := context.WithTimeout(param.Ctx.Request.Context(), 300*time.Millisecond)
	defer cancel()
	override, err := model.GetActiveRouteSwitchOverride(ctx, tokenId, original.Slot.Id, common.GetTimestamp())
	if err != nil {
		return nil, nil, fmt.Errorf("读取令牌线路切换状态失败: %w", err)
	}
	if override == nil || (lockedOnly && !override.LockOnSwitch) {
		return nil, nil, nil
	}
	if !lockedOnly && override.TargetLineId == original.Line.Id {
		return nil, nil, nil
	}
	config := model.RouteSwitchRuleConfig{ChannelId: override.ChannelId, RouteSlotId: override.RouteSlotId, TargetLineId: override.TargetLineId}
	line, candidates, err := routeSwitchTarget(ctx, &config, param.ModelName, param.RequestPath, param.RequireResponsesWebSocket)
	if err != nil || len(candidates) == 0 {
		if override.LockOnSwitch {
			return nil, nil, errors.New("锁定线路暂无可用渠道，请联系管理员")
		}
		return nil, nil, nil
	}
	if checkAuthorized != nil && !checkAuthorized(*line) {
		if override.LockOnSwitch {
			return nil, nil, errors.New("当前账号无权使用锁定线路，请联系管理员")
		}
		return nil, nil, nil
	}
	return &routeSwitchRequestSelection{
		selection:       model.EffectiveRouteLineSelection{Slot: original.Slot, Line: *line, Source: model.RouteLineSourceAutomatic},
		sourceChannelId: override.ChannelId,
	}, candidates, nil
}

type RouteSwitchSimulation struct {
	Matched bool   `json:"matched"`
	Outcome string `json:"outcome"`
	Reason  string `json:"reason"`
}

func ValidateRouteSwitchRule(ctx context.Context, config *model.RouteSwitchRuleConfig) error {
	config.Name = strings.TrimSpace(config.Name)
	if config.Name == "" || len([]rune(config.Name)) > 64 {
		return errors.New("rule name must contain 1 to 64 characters")
	}
	switch config.RequestType {
	case model.RouteSwitchNonStream, model.RouteSwitchStream, model.RouteSwitchAll:
	default:
		return errors.New("invalid request type")
	}
	if config.Mode != model.RouteSwitchAuto && config.Mode != model.RouteSwitchObserve {
		return errors.New("invalid execution mode")
	}
	if config.WindowSeconds < 10 || config.WindowSeconds > 600 || config.Threshold < 1 || config.Threshold > 500 ||
		config.RestoreMinutes < 0 || config.RestoreMinutes > 1440 {
		return errors.New("invalid request window, threshold, or restore time")
	}
	if config.RouteSlotId <= 0 || config.TargetLineId <= 0 || config.ChannelId < 0 || config.SourceLineId < 0 ||
		(config.ChannelId > 0) == (config.SourceLineId > 0) {
		return errors.New("select one source and a target route line")
	}
	if config.SourceLineId > 0 {
		if config.SourceLineId == config.TargetLineId {
			return errors.New("source and target route lines must be different")
		}
		source, err := model.GetRouteLineById(config.SourceLineId)
		if err != nil {
			return err
		}
		if !source.Enabled || source.SlotId == nil || *source.SlotId != config.RouteSlotId {
			return errors.New("source route line must be enabled and belong to the selected slot")
		}
	} else {
		channel, err := model.GetChannelById(config.ChannelId, false)
		if err != nil {
			return err
		}
		if channel.Status != common.ChannelStatusEnabled {
			return errors.New("source channel is disabled")
		}
	}
	_, candidates, err := routeSwitchTarget(ctx, config, "", "", false)
	if err != nil {
		return err
	}
	if len(candidates) == 0 {
		return errors.New("target line must belong to the selected slot and have an eligible enabled channel")
	}
	return nil
}

// routeSwitchTarget uses the same model and endpoint checks as normal routing.
func routeSwitchTarget(ctx context.Context, config *model.RouteSwitchRuleConfig, modelName, path string, requireResponsesWS bool) (*model.RouteLine, []model.ChannelRouteBinding, error) {
	line, err := model.GetRouteSwitchTarget(ctx, config.TargetLineId)
	if err != nil {
		return nil, nil, err
	}
	if !line.Enabled || line.Slot == nil || !line.Slot.Enabled || line.Slot.Id != config.RouteSlotId {
		return line, nil, nil
	}
	return line, routeSwitchTargetBindings(line.Bindings, config.ChannelId, modelName, path, requireResponsesWS), nil
}

func routeSwitchTargetBindings(bindings []model.ChannelRouteBinding, sourceChannelId int, modelName, path string, requireResponsesWS bool) []model.ChannelRouteBinding {
	candidates := make([]model.ChannelRouteBinding, 0, len(bindings))
	for _, binding := range bindings {
		if binding.Enabled && binding.ChannelId != sourceChannelId &&
			binding.Channel != nil && binding.Channel.Status == common.ChannelStatusEnabled {
			candidates = append(candidates, binding)
		}
	}
	if modelName != "" {
		return filterRouteLineBindings(candidates, modelName, path, requireResponsesWS)
	}
	return candidates
}

func SimulateRouteSwitchRule(ctx context.Context, config model.RouteSwitchRuleConfig, count int, requestType string) (RouteSwitchSimulation, error) {
	result := RouteSwitchSimulation{Outcome: "no_match"}
	switch {
	case !config.Enabled:
		result.Reason = "disabled"
	case config.RequestType != model.RouteSwitchAll && config.RequestType != requestType:
		result.Reason = "request_type_mismatch"
	case count < config.Threshold:
		result.Reason = "below_threshold"
	case config.Mode == model.RouteSwitchObserve:
		result.Matched, result.Outcome = true, "observed"
	default:
		_, candidates, err := routeSwitchTarget(ctx, &config, "", "", false)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return result, err
		}
		if len(candidates) == 0 {
			result.Reason = "route_unavailable"
		} else {
			result.Matched, result.Outcome = true, "would_switch"
		}
	}
	return result, nil
}

var routeSwitchRules struct {
	sync.Mutex
	refreshAt time.Time
	byChannel map[int][]model.RouteSwitchRule
	byLine    map[int][]model.RouteSwitchRule
}

func InvalidateRouteSwitchRules() {
	routeSwitchRules.Lock()
	defer routeSwitchRules.Unlock()
	routeSwitchRules.refreshAt = time.Time{}
}

func routeSwitchRulesForAttempt(ctx context.Context, attempt RouteSwitchAttempt, now time.Time) ([]model.RouteSwitchRule, error) {
	routeSwitchRules.Lock()
	defer routeSwitchRules.Unlock()
	if !now.Before(routeSwitchRules.refreshAt) {
		rules, err := model.ListEnabledRouteSwitchRules(ctx)
		routeSwitchRules.refreshAt = now.Add(3 * time.Second)
		if err != nil {
			routeSwitchRules.byChannel = nil
			routeSwitchRules.byLine = nil
			return nil, err
		}
		byChannel := make(map[int][]model.RouteSwitchRule)
		byLine := make(map[int][]model.RouteSwitchRule)
		for _, rule := range rules {
			if rule.SourceLineId > 0 {
				byLine[rule.SourceLineId] = append(byLine[rule.SourceLineId], rule)
			} else {
				byChannel[rule.ChannelId] = append(byChannel[rule.ChannelId], rule)
			}
		}
		routeSwitchRules.byChannel = byChannel
		routeSwitchRules.byLine = byLine
	}
	channelRules := routeSwitchRules.byChannel[attempt.ChannelId]
	lineRules := routeSwitchRules.byLine[attempt.RouteLineId]
	if len(channelRules) == 0 {
		return lineRules, nil
	}
	if len(lineRules) == 0 {
		return channelRules, nil
	}
	rules := slices.Concat(channelRules, lineRules)
	slices.SortFunc(rules, func(a, b model.RouteSwitchRule) int { return a.Id - b.Id })
	return rules, nil
}

type RouteSwitchAttempt struct {
	UserId                    int
	TokenId                   int
	ChannelId                 int
	ChannelName               string
	RouteSlotId               int
	RouteLineId               int
	RouteLine                 string
	RequestId                 string
	ModelName                 string
	RequestPath               string
	IsStream                  bool
	RequireResponsesWebSocket bool
}

func TrackRouteSwitchAttempt(ctx context.Context, attempt RouteSwitchAttempt) error {
	if attempt.TokenId <= 0 || attempt.ChannelId <= 0 || attempt.RouteSlotId <= 0 || attempt.RequestId == "" {
		return nil
	}
	now := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	rules, err := routeSwitchRulesForAttempt(ctx, attempt, now)
	if err != nil {
		return err
	}
	requestType := model.RouteSwitchNonStream
	if attempt.IsStream {
		requestType = model.RouteSwitchStream
	}
	var failures []error
	for _, rule := range rules {
		if rule.RouteSlotId != attempt.RouteSlotId || (rule.RequestType != requestType && rule.RequestType != model.RouteSwitchAll) {
			continue
		}
		key := fmt.Sprintf("route-switch:{%d:%d:%d}", rule.Id, rule.Revision, attempt.TokenId)
		window := time.Duration(rule.WindowSeconds) * time.Second
		count, err := claimRouteSwitchWindow(ctx, key, attempt.RequestId, now, window, rule.Threshold)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if count == 0 {
			continue
		}
		record := model.RouteSwitchRecord{
			RuleId: rule.Id, RuleName: rule.Name, TokenId: attempt.TokenId,
			ChannelName: attempt.ChannelName, FromLineName: attempt.RouteLine, ObservedCount: count, Threshold: rule.Threshold,
			WindowSeconds: rule.WindowSeconds, RequestType: requestType, Mode: rule.Mode,
			CreatedAt: now.Unix(), Status: model.RouteSwitchObserved, RequestId: attempt.RequestId,
		}
		line, candidates, err := routeSwitchTarget(ctx, &rule.RouteSwitchRuleConfig, attempt.ModelName, attempt.RequestPath, attempt.RequireResponsesWebSocket)
		if line != nil {
			record.ToLineName = line.Name
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = nil
		}
		if rule.Mode == model.RouteSwitchAuto {
			if len(candidates) > 0 && line != nil {
				ownerId := attempt.UserId
				if ownerId <= 0 {
					if owners, ownerErr := model.ListTokenOwnerUserIds(0, []int{attempt.TokenId}); ownerErr == nil && len(owners) > 0 {
						ownerId = owners[0]
					}
				}
				authorized := true
				if snapshots, snapErr := model.GetUserRouteLineAccessSnapshots(ownerId, []int{line.Id}); snapErr != nil {
					err = snapErr
				} else {
					snap, ok := snapshots[line.Id]
					if !ok {
						snap = model.RouteLineAccessSnapshot{AccessMode: line.EffectiveAccessMode()}
					}
					if !model.IsActorAuthorizedForSnapshot(model.RouteLineAccessActor{UserId: ownerId, IsAdmin: false}, snap) {
						authorized = ownerId > 0 && model.IsAdmin(ownerId)
					}
				}
				if err == nil {
					if authorized {
						record.Status = model.RouteSwitchActive
					} else {
						record.Status, record.Reason = model.RouteSwitchSkipped, "route_access_denied"
					}
				}
			} else {
				record.Status, record.Reason = model.RouteSwitchSkipped, "route_unavailable"
			}
		}
		if err == nil {
			err = model.RecordRouteSwitchHit(ctx, rule, record, now.Unix())
		}
		if err != nil {
			failures = append(failures, err, releaseRouteSwitchWindow(key, attempt.RequestId))
		}
	}
	return errors.Join(failures...)
}
