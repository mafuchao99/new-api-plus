package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

type routeLineMatchedChannels struct {
	selection model.EffectiveRouteLineSelection
	bindings  []model.ChannelRouteBinding
}

type unavailableCustomRouteLine struct {
	selection model.EffectiveRouteLineSelection
	bindings  []model.ChannelRouteBinding
}

const routeSwitchRequestSelectionKey = "route_switch_request_selection"

type routeSwitchRequestSelection struct {
	selection       model.EffectiveRouteLineSelection
	sourceChannelId int
}

func GetRouteLineSatisfiedChannel(param *RetryParam) (*model.Channel, *model.EffectiveRouteLineSelection, bool, error) {
	selected, automatic, matched, err := resolveEffectiveRouteLine(param)
	if err != nil {
		clearRouteLineContext(param.Ctx)
		if selected != nil {
			sel := selected.selection
			return nil, &sel, matched, err
		}
		return nil, nil, matched, err
	}
	if !matched || selected == nil {
		clearRouteLineContext(param.Ctx)
		return nil, nil, false, nil
	}
	channel, err := selectRouteLineBindingChannel(selected.bindings, param.IsStream, param.GetRetry())
	if err != nil {
		clearRouteLineContext(param.Ctx)
		return nil, nil, true, err
	}
	setRouteLineContext(param.Ctx, selected.selection)
	if automatic != nil {
		param.Ctx.Set(routeSwitchRequestSelectionKey, *automatic)
	}
	return channel, &selected.selection, true, nil
}

// ValidateLockedRouteLineChannel re-evaluates route-line permissions, custom
// overrides, automatic switches, and channel bindings for a subsequent request
// on a persistent connection. If the active route line or channel eligibility
// changed, it returns an error so the caller forces a reconnect.
func ValidateLockedRouteLineChannel(c *gin.Context, modelName, requestPath string, lockedChannelID, lockedRouteLineID, lockedRouteSlotID int, requireResponsesWS bool) error {
	param := &RetryParam{
		Ctx:                       c,
		ModelName:                 modelName,
		RequestPath:               requestPath,
		IsStream:                  true,
		RequireResponsesWebSocket: requireResponsesWS,
	}
	selected, _, matched, err := resolveEffectiveRouteLine(param)
	if lockedRouteLineID == 0 {
		if err != nil || matched {
			return errors.New("route line policy changed; reconnect required")
		}
		clearRouteLineContext(c)
		return nil
	}
	if err != nil {
		return err
	}
	if !matched || selected == nil {
		return errors.New("route line is no longer active for this model; reconnect required")
	}
	if selected.selection.Line.Id != lockedRouteLineID || (lockedRouteSlotID > 0 && selected.selection.Slot.Id != lockedRouteSlotID) {
		return errors.New("effective route line changed; reconnect required")
	}
	for _, binding := range selected.bindings {
		if binding.ChannelId == lockedChannelID {
			setRouteLineContext(c, selected.selection)
			return nil
		}
	}
	return errors.New("channel binding on route line is no longer enabled; reconnect required")
}

func resolveEffectiveRouteLine(param *RetryParam) (*routeLineMatchedChannels, *routeSwitchRequestSelection, bool, error) {
	if param == nil || param.Ctx == nil || strings.TrimSpace(param.ModelName) == "" {
		return nil, nil, false, nil
	}

	tokenId := common.GetContextKeyInt(param.Ctx, constant.ContextKeyTokenId)
	if tokenId <= 0 {
		return nil, nil, false, nil
	}

	cachedSwitch, switchChecked := param.Ctx.Get(routeSwitchRequestSelectionKey)
	if chosen, ok := cachedSwitch.(routeSwitchRequestSelection); ok {
		// The middleware selected and priced this line before the first attempt.
		// Retries may change channels, but must preserve its billing line.
		bindings, err := model.ListEnabledRouteLineBindings([]int{chosen.selection.Line.Id})
		if err != nil {
			return nil, nil, true, err
		}
		candidates := routeSwitchTargetBindings(bindings, chosen.sourceChannelId, param.ModelName, param.RequestPath, param.RequireResponsesWebSocket)
		return &routeLineMatchedChannels{selection: chosen.selection, bindings: candidates}, nil, true, nil
	}
	if !switchChecked {
		param.Ctx.Set(routeSwitchRequestSelectionKey, nil)
	}

	// 核心规则：
	// 1. 先按 API key 计算每个槽位最终生效的线路。
	// 2. 一个槽位最多只产出一条线路：有覆盖用覆盖，没有覆盖才用槽位默认。
	// 3. 再用这些最终线路去匹配当前请求模型，命中后才进入线路渠道池。
	selections, err := model.ListEffectiveRouteLineSelections(tokenId)
	if err != nil {
		return nil, nil, false, err
	}

	routeLineIds := make([]int, 0, len(selections))
	for _, selection := range selections {
		routeLineIds = append(routeLineIds, selection.Line.Id)
	}

	var bindings []model.ChannelRouteBinding
	if len(routeLineIds) > 0 {
		bindings, err = model.ListEnabledRouteLineBindings(routeLineIds)
		if err != nil {
			return nil, nil, false, err
		}
	}

	bindingsByLine := make(map[int][]model.ChannelRouteBinding, len(routeLineIds))
	for _, binding := range bindings {
		bindingsByLine[binding.RouteLineId] = append(bindingsByLine[binding.RouteLineId], binding)
	}

	matchedLines := make([]routeLineMatchedChannels, 0, len(selections))
	unavailableCustomLines := make([]unavailableCustomRouteLine, 0)
	var unavailableDefaults []model.EffectiveRouteLineSelection
	for _, selection := range selections {
		lineBindings := bindingsByLine[selection.Line.Id]
		if selection.Line.Enabled {
			candidates := filterRouteLineBindings(lineBindings, param.ModelName, param.RequestPath, param.RequireResponsesWebSocket)
			if len(candidates) > 0 {
				matchedLines = append(matchedLines, routeLineMatchedChannels{
					selection: selection,
					bindings:  candidates,
				})
				continue
			}
		}
		if selection.Source == model.RouteLineSourceCustom {
			unavailableCustomLines = append(unavailableCustomLines, unavailableCustomRouteLine{
				selection: selection,
				bindings:  lineBindings,
			})
		} else if !switchChecked && (routeLineBindingsClaimModel(lineBindings, param.ModelName, param.RequestPath) ||
			routeLineModelPricesClaimModel(selection.Line.ModelPrices, param.ModelName)) {
			unavailableDefaults = append(unavailableDefaults, selection)
		}
	}

	failedSelection, err := findUnavailableCustomRouteLineForModel(unavailableCustomLines, param.ModelName, param.RequestPath)
	if err != nil {
		return nil, nil, true, err
	}

	var automatic *routeSwitchRequestSelection
	var selected routeLineMatchedChannels
	if failedSelection != nil || len(matchedLines) == 0 {
		// Only locks survive an unavailable original line. Keep the original
		// slot's model scope so the target cannot take traffic from other slots.
		fallbacks := unavailableDefaults
		if failedSelection != nil {
			fallbacks = []model.EffectiveRouteLineSelection{*failedSelection}
		}
		if !switchChecked {
			for _, original := range fallbacks {
				automatic, bindings, err = resolveRouteSwitchSelection(param, tokenId, original, true)
				if err != nil {
					return &routeLineMatchedChannels{selection: original}, nil, true, err
				}
				if automatic != nil {
					break
				}
			}
			// If a locked token's original source line was cleaned up (bindings/prices
			// removed or cleared as slot default), keep the lock effective using the
			// slot's and locked target line's own model ownership.
			if automatic == nil && failedSelection == nil {
				automatic, bindings, err = resolveLockedRouteSwitchFallback(param, tokenId)
				if err != nil {
					return nil, nil, true, err
				}
			}
		}
		if automatic == nil {
			if failedSelection != nil {
				return &routeLineMatchedChannels{selection: *failedSelection}, nil, true, fmt.Errorf("所选线路「%s」暂无可用渠道或线路已关闭，请联系管理员或在 API 密钥中切换线路", failedSelection.Line.Name)
			}
			return nil, nil, false, nil
		}
	} else {
		selected = matchedLines[0]
		if len(matchedLines) > 1 {
			logger.LogWarn(param.Ctx, fmt.Sprintf(
				"模型 %s 同时命中 %d 条线路，按槽位排序使用线路#%d（%s），请检查线路模型覆盖是否重复",
				param.ModelName,
				len(matchedLines),
				selected.selection.Line.Id,
				selected.selection.Line.Name,
			))
		}
		if !switchChecked {
			automatic, bindings, err = resolveRouteSwitchSelection(param, tokenId, selected.selection, false)
			if err != nil {
				return &routeLineMatchedChannels{selection: selected.selection}, nil, true, err
			}
		}
	}
	if automatic != nil {
		selected.selection = automatic.selection
		selected.bindings = bindings
	}
	return &selected, automatic, true, nil
}

func resolveLockedRouteSwitchFallback(param *RetryParam, tokenId int) (*routeSwitchRequestSelection, []model.ChannelRouteBinding, error) {
	locks, err := model.ListActiveRouteSwitchLocks([]int{tokenId})
	if err != nil {
		return nil, nil, fmt.Errorf("读取令牌线路锁定状态失败: %w", err)
	}
	if len(locks) == 0 {
		return nil, nil, nil
	}

	slotIds := make([]int, 0, len(locks))
	seenSlotIds := make(map[int]struct{}, len(locks))
	for _, lock := range locks {
		if lock.RouteSlotId <= 0 {
			continue
		}
		if _, ok := seenSlotIds[lock.RouteSlotId]; ok {
			continue
		}
		seenSlotIds[lock.RouteSlotId] = struct{}{}
		slotIds = append(slotIds, lock.RouteSlotId)
	}
	slotClaims, err := routeSlotModelClaims(slotIds, param.ModelName, param.RequestPath)
	if err != nil {
		return nil, nil, err
	}

	ctx, cancel := context.WithTimeout(param.Ctx.Request.Context(), 300*time.Millisecond)
	defer cancel()
	now := common.GetTimestamp()

	for _, lock := range locks {
		override, err := model.GetActiveRouteSwitchOverride(ctx, tokenId, lock.RouteSlotId, now)
		if err != nil {
			return nil, nil, fmt.Errorf("读取令牌线路切换状态失败: %w", err)
		}
		if override == nil || !override.LockOnSwitch {
			continue
		}
		targetLine, err := model.GetRouteSwitchTarget(ctx, override.TargetLineId)
		if err != nil {
			if slotClaims[override.RouteSlotId] {
				return nil, nil, errors.New("锁定线路暂无可用渠道，请联系管理员")
			}
			continue
		}
		if targetLine.Slot == nil || !targetLine.Slot.Enabled || targetLine.Slot.Id != override.RouteSlotId {
			if slotClaims[override.RouteSlotId] {
				return nil, nil, errors.New("锁定线路暂无可用渠道，请联系管理员")
			}
			continue
		}
		claimsModel := slotClaims[override.RouteSlotId] ||
			routeLineBindingsClaimModel(targetLine.Bindings, param.ModelName, param.RequestPath) ||
			routeLineModelPricesClaimModel(targetLine.ModelPrices, param.ModelName)
		if !claimsModel {
			continue
		}
		var candidates []model.ChannelRouteBinding
		if targetLine.Enabled {
			candidates = routeSwitchTargetBindings(targetLine.Bindings, override.ChannelId, param.ModelName, param.RequestPath, param.RequireResponsesWebSocket)
		}
		if len(candidates) == 0 {
			return nil, nil, errors.New("锁定线路暂无可用渠道，请联系管理员")
		}
		return &routeSwitchRequestSelection{
			selection: model.EffectiveRouteLineSelection{
				Slot:   *targetLine.Slot,
				Line:   *targetLine,
				Source: model.RouteLineSourceAutomatic,
			},
			sourceChannelId: override.ChannelId,
		}, candidates, nil
	}
	return nil, nil, nil
}

func filterRouteLineBindings(bindings []model.ChannelRouteBinding, modelName string, requestPath string, requireResponsesWS bool) []model.ChannelRouteBinding {
	candidates := make([]model.ChannelRouteBinding, 0, len(bindings))
	for _, binding := range bindings {
		if !binding.Enabled || binding.Channel == nil {
			continue
		}
		if binding.Channel.Status != common.ChannelStatusEnabled {
			continue
		}
		if !model.ChannelSupportsModelName(binding.Channel, modelName) {
			continue
		}
		if !model.ChannelSupportsRequestPath(binding.Channel, requestPath) {
			continue
		}
		if requireResponsesWS && !model.ChannelSupportsResponsesWebSocket(binding.Channel, requestPath) {
			continue
		}
		candidates = append(candidates, binding)
	}
	return candidates
}

func findUnavailableCustomRouteLineForModel(lines []unavailableCustomRouteLine, modelName string, requestPath string) (*model.EffectiveRouteLineSelection, error) {
	if len(lines) == 0 {
		return nil, nil
	}

	slotIds := make([]int, 0, len(lines))
	seenSlotIds := make(map[int]struct{}, len(lines))
	for _, item := range lines {
		if item.selection.Slot.Id <= 0 {
			continue
		}
		if _, ok := seenSlotIds[item.selection.Slot.Id]; ok {
			continue
		}
		seenSlotIds[item.selection.Slot.Id] = struct{}{}
		slotIds = append(slotIds, item.selection.Slot.Id)
	}

	slotClaims, err := routeSlotModelClaims(slotIds, modelName, requestPath)
	if err != nil {
		return nil, err
	}

	for _, item := range lines {
		// 自定义线路是用户显式选择的强约束：
		// 如果这条线路本身或同槽位其它线路能说明“当前模型属于这个槽位”，
		// 但自定义线路没有可用渠道，就直接失败，避免静默回退到其它价格。
		if routeLineBindingsClaimModel(item.bindings, modelName, requestPath) ||
			routeLineModelPricesClaimModel(item.selection.Line.ModelPrices, modelName) ||
			slotClaims[item.selection.Slot.Id] {
			selection := item.selection
			return &selection, nil
		}
	}
	return nil, nil
}

func routeSlotModelClaims(slotIds []int, modelName string, requestPath string) (map[int]bool, error) {
	claims := make(map[int]bool)
	if len(slotIds) == 0 {
		return claims, nil
	}

	lines, err := model.ListEnabledRouteLinesBySlotIds(slotIds)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return claims, nil
	}

	lineIds := make([]int, 0, len(lines))
	lineById := make(map[int]model.RouteLine, len(lines))
	for _, line := range lines {
		lineIds = append(lineIds, line.Id)
		lineById[line.Id] = line
	}

	bindings, err := model.ListEnabledRouteLineBindings(lineIds)
	if err != nil {
		return nil, err
	}
	bindingsByLine := make(map[int][]model.ChannelRouteBinding, len(lineIds))
	for _, binding := range bindings {
		bindingsByLine[binding.RouteLineId] = append(bindingsByLine[binding.RouteLineId], binding)
	}

	for _, line := range lineById {
		if line.SlotId == nil {
			continue
		}
		if routeLineModelPricesClaimModel(line.ModelPrices, modelName) ||
			routeLineBindingsClaimModel(bindingsByLine[line.Id], modelName, requestPath) {
			claims[*line.SlotId] = true
		}
	}
	return claims, nil
}

func routeLineBindingsClaimModel(bindings []model.ChannelRouteBinding, modelName string, requestPath string) bool {
	for _, binding := range bindings {
		if !binding.Enabled || binding.Channel == nil {
			continue
		}
		if !model.ChannelSupportsModelName(binding.Channel, modelName) {
			continue
		}
		if !model.ChannelSupportsRequestPath(binding.Channel, requestPath) {
			continue
		}
		return true
	}
	return false
}

func routeLineModelPricesClaimModel(prices []model.RouteLineModelPrice, modelName string) bool {
	modelName = strings.TrimSpace(modelName)
	if modelName == "" {
		return false
	}
	formattedModelName := ratio_setting.FormatMatchingModelName(modelName)
	for _, price := range prices {
		if !price.Enabled {
			continue
		}
		priceModelName := strings.TrimSpace(price.ModelName)
		if priceModelName == modelName || priceModelName == formattedModelName {
			return true
		}
	}
	return false
}

func selectRouteLineBindingChannel(bindings []model.ChannelRouteBinding, isStream bool, retry int) (*model.Channel, error) {
	if len(bindings) == 0 {
		return nil, errors.New("线路没有可用渠道")
	}

	bindingsByPriority := make(map[int][]model.ChannelRouteBinding, len(bindings))
	priorities := make([]int, 0, len(bindings))
	for _, binding := range bindings {
		priority := binding.Priority
		if !isStream && binding.NonStreamPriority != nil {
			priority = *binding.NonStreamPriority
		}
		if len(bindingsByPriority[priority]) == 0 {
			priorities = append(priorities, priority)
		}
		bindingsByPriority[priority] = append(bindingsByPriority[priority], binding)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(priorities)))

	if retry >= len(priorities) {
		retry = len(priorities) - 1
	}
	if retry < 0 {
		retry = 0
	}
	targetBindings := bindingsByPriority[priorities[retry]]
	if len(targetBindings) == 1 {
		return targetBindings[0].Channel, nil
	}

	sumWeight := 0
	for _, binding := range targetBindings {
		sumWeight += max(binding.Weight, 0)
	}

	smoothingFactor := 1
	smoothingAdjustment := 0
	if sumWeight == 0 {
		sumWeight = len(targetBindings) * 100
		smoothingAdjustment = 100
	} else if sumWeight/len(targetBindings) < 10 {
		smoothingFactor = 100
	}

	totalWeight := sumWeight * smoothingFactor
	if totalWeight <= 0 {
		return targetBindings[0].Channel, nil
	}
	randomWeight := common.GetRandomInt(totalWeight)
	for _, binding := range targetBindings {
		weight := max(binding.Weight, 0)
		randomWeight -= weight*smoothingFactor + smoothingAdjustment
		if randomWeight < 0 {
			return binding.Channel, nil
		}
	}
	return targetBindings[len(targetBindings)-1].Channel, nil
}

func setRouteLineContext(c *gin.Context, selection model.EffectiveRouteLineSelection) {
	common.SetContextKey(c, constant.ContextKeyRouteLineId, selection.Line.Id)
	common.SetContextKey(c, constant.ContextKeyRouteLineName, selection.Line.Name)
	common.SetContextKey(c, constant.ContextKeyRouteSlotId, selection.Slot.Id)
	common.SetContextKey(c, constant.ContextKeyRouteSlotName, selection.Slot.Name)
	common.SetContextKey(c, constant.ContextKeyRouteLineSource, selection.Source)
}

func clearRouteLineContext(c *gin.Context) {
	if c == nil || c.Keys == nil {
		return
	}
	delete(c.Keys, string(constant.ContextKeyRouteLineId))
	delete(c.Keys, string(constant.ContextKeyRouteLineName))
	delete(c.Keys, string(constant.ContextKeyRouteSlotId))
	delete(c.Keys, string(constant.ContextKeyRouteSlotName))
	delete(c.Keys, string(constant.ContextKeyRouteLineSource))
}
