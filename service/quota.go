package service

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"

	"github.com/bytedance/gopkg/util/gopool"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type TokenDetails struct {
	TextTokens          int
	AudioTokens         int
	CachedTokens        int
	CacheCreationTokens int
	ImageTokens         int
	ImageExcluded       bool
}

type QuotaInfo struct {
	toolCallSummary
	InputDetails         TokenDetails
	OutputDetails        TokenDetails
	ModelName            string
	UsePrice             bool
	ModelPrice           float64
	ModelRatio           float64
	GroupRatio           float64
	CompletionRatio      float64
	AudioRatio           float64
	AudioCompletionRatio float64
	CacheRatio           float64
	CacheCreationRatio   float64
	ImageRatio           float64
	OtherRatios          map[string]float64
}

func hasCustomModelRatio(modelName string, currentRatio float64) bool {
	defaultRatio, exists := ratio_setting.GetDefaultModelRatioMap()[modelName]
	if !exists {
		return true
	}
	return currentRatio != defaultRatio
}

func calculateAudioQuota(info QuotaInfo) (int, *common.QuotaClamp) {
	if info.UsePrice {
		modelPrice := decimal.NewFromFloat(info.ModelPrice)
		quotaPerUnit := decimal.NewFromFloat(common.QuotaPerUnit)
		groupRatio := decimal.NewFromFloat(info.GroupRatio)

		quota := modelPrice.Mul(quotaPerUnit).Mul(groupRatio).Add(info.ToolCallSurchargeQuota)
		for _, otherRatio := range info.OtherRatios {
			quota = quota.Mul(decimal.NewFromFloat(otherRatio))
		}
		return common.QuotaFromDecimalChecked(quota)
	}

	completionRatio := decimal.NewFromFloat(info.CompletionRatio)
	audioRatio := decimal.NewFromFloat(info.AudioRatio)
	audioCompletionRatio := decimal.NewFromFloat(info.AudioCompletionRatio)
	cacheRatio := decimal.NewFromFloat(info.CacheRatio)
	cacheCreationRatio := decimal.NewFromFloat(info.CacheCreationRatio)
	imageRatio := decimal.NewFromFloat(info.ImageRatio)

	groupRatio := decimal.NewFromFloat(info.GroupRatio)
	modelRatio := decimal.NewFromFloat(info.ModelRatio)
	ratio := groupRatio.Mul(modelRatio)

	inputTextTokens := max(0, info.InputDetails.TextTokens)
	outputTextTokens := max(0, info.OutputDetails.TextTokens)
	inputAudioTokens := max(0, info.InputDetails.AudioTokens)
	outputAudioTokens := max(0, info.OutputDetails.AudioTokens)
	cachedTokens := max(0, info.InputDetails.CachedTokens)
	cacheCreationTokens := max(0, info.InputDetails.CacheCreationTokens)
	imageTokens := max(0, info.InputDetails.ImageTokens)

	// Avoid double counting cache/image tokens when audio input accounts for
	// part or all of the prompt.
	if inputAudioTokens > 0 {
		rem := inputTextTokens
		if !info.InputDetails.ImageExcluded {
			if imageTokens > rem {
				imageTokens = rem
			}
			rem -= imageTokens
		}
		if cachedTokens > rem {
			cachedTokens = rem
		}
		rem -= cachedTokens
		if cacheCreationTokens > rem {
			cacheCreationTokens = rem
		}
	}

	baseInputTextTokens := inputTextTokens - cachedTokens - cacheCreationTokens
	if !info.InputDetails.ImageExcluded {
		baseInputTextTokens -= imageTokens
	}
	if baseInputTextTokens < 0 {
		baseInputTextTokens = 0
	}

	quota := decimal.Zero
	quota = quota.Add(decimal.NewFromInt(int64(baseInputTextTokens)))
	if cachedTokens > 0 {
		quota = quota.Add(decimal.NewFromInt(int64(cachedTokens)).Mul(cacheRatio))
	}
	if cacheCreationTokens > 0 {
		quota = quota.Add(decimal.NewFromInt(int64(cacheCreationTokens)).Mul(cacheCreationRatio))
	}
	if imageTokens > 0 {
		quota = quota.Add(decimal.NewFromInt(int64(imageTokens)).Mul(imageRatio))
	}
	quota = quota.Add(decimal.NewFromInt(int64(outputTextTokens)).Mul(completionRatio))
	quota = quota.Add(decimal.NewFromInt(int64(inputAudioTokens)).Mul(audioRatio))
	quota = quota.Add(decimal.NewFromInt(int64(outputAudioTokens)).Mul(audioRatio).Mul(audioCompletionRatio))

	quota = quota.Mul(ratio).Add(info.ToolCallSurchargeQuota)
	for _, otherRatio := range info.OtherRatios {
		quota = quota.Mul(decimal.NewFromFloat(otherRatio))
	}

	// If ratio is not zero and quota is less than or equal to zero, set quota to 1
	if !ratio.IsZero() && quota.LessThanOrEqual(decimal.Zero) {
		quota = decimal.NewFromInt(1)
	}

	return common.QuotaFromDecimalChecked(quota)
}

func buildAudioQuotaInfo(relayInfo *relaycommon.RelayInfo, usage *dto.Usage) QuotaInfo {
	if usage == nil {
		usage = &dto.Usage{}
	}
	modelName := relayInfo.OriginModelName
	promptTokens := max(0, usage.PromptTokens)
	completionTokens := max(0, usage.CompletionTokens)
	audioInputTokens := max(0, usage.PromptTokensDetails.AudioTokens)
	audioOutTokens := max(0, usage.CompletionTokenDetails.AudioTokens)
	imageTokens := max(0, usage.PromptTokensDetails.ImageTokens)

	textInputTokens := max(0, usage.PromptTokensDetails.TextTokens)
	imageExcluded := false
	if textInputTokens == 0 && promptTokens > audioInputTokens {
		textInputTokens = promptTokens - audioInputTokens
	} else if textInputTokens > 0 && imageTokens > 0 && textInputTokens+audioInputTokens+imageTokens <= promptTokens {
		imageExcluded = true
	}

	textOutTokens := max(0, usage.CompletionTokenDetails.TextTokens)
	if textOutTokens == 0 && completionTokens > audioOutTokens {
		textOutTokens = completionTokens - audioOutTokens
	}

	return QuotaInfo{
		InputDetails: TokenDetails{
			TextTokens:          textInputTokens,
			AudioTokens:         audioInputTokens,
			CachedTokens:        max(0, usage.PromptTokensDetails.CachedTokens),
			CacheCreationTokens: usage.PromptTokensDetails.CacheCreationTokensTotal(),
			ImageTokens:         imageTokens,
			ImageExcluded:       imageExcluded,
		},
		OutputDetails: TokenDetails{
			TextTokens:  textOutTokens,
			AudioTokens: audioOutTokens,
		},
		ModelName:            modelName,
		UsePrice:             relayInfo.PriceData.UsePrice,
		ModelPrice:           relayInfo.PriceData.ModelPrice,
		ModelRatio:           relayInfo.PriceData.ModelRatio,
		GroupRatio:           relayInfo.PriceData.GroupRatioInfo.GroupRatio,
		CompletionRatio:      relayInfo.PriceData.CompletionRatio,
		AudioRatio:           relayInfo.PriceData.AudioRatio,
		AudioCompletionRatio: relayInfo.PriceData.AudioCompletionRatio,
		CacheRatio:           relayInfo.PriceData.CacheRatio,
		CacheCreationRatio:   relayInfo.PriceData.CacheCreationRatio,
		ImageRatio:           relayInfo.PriceData.ImageRatio,
		OtherRatios:          relayInfo.PriceData.OtherRatios,
	}
}

func calculateAudioConsumeQuota(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, usage *dto.Usage) (int, QuotaInfo, *billingexpr.TieredResult, bool) {
	if usage == nil {
		usage = &dto.Usage{}
	}
	var tieredUsedVars map[string]bool
	if snap := relayInfo.TieredBillingSnapshot; snap != nil {
		tieredUsedVars = billingexpr.UsedVars(snap.ExprString)
	}
	quotaInfo := buildAudioQuotaInfo(relayInfo, usage)
	if relayInfo.ResponsesUsageInfo != nil {
		quotaInfo.ToolCallSurchargeQuota = calculateToolCallSurcharge(ctx, relayInfo, &quotaInfo.toolCallSummary)
	}
	tieredOk, quota, tieredResult := TryTieredSettle(relayInfo, BuildTieredTokenParams(usage, false, tieredUsedVars))
	if tieredOk {
		quota = composeTieredQuota(relayInfo, quotaInfo.toolCallSummary, quota, tieredResult)
	} else {
		var clamp *common.QuotaClamp
		quota, clamp = calculateAudioQuota(quotaInfo)
		noteQuotaClamp(relayInfo, clamp)
	}

	totalTokens := usage.PromptTokens + usage.CompletionTokens
	if totalTokens == 0 {
		totalTokens = usage.TotalTokens
	}
	if totalTokens == 0 {
		quota = 0
	}
	return quota, quotaInfo, tieredResult, tieredOk
}

func PreWssConsumeQuota(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, usage *dto.RealtimeUsage) error {
	if relayInfo.UsePrice {
		return nil
	}
	userQuota, err := model.GetUserQuota(relayInfo.UserId, false)
	if err != nil {
		return err
	}

	token, err := model.GetTokenByKey(strings.TrimPrefix(relayInfo.TokenKey, "sk-"), false)
	if err != nil {
		return err
	}

	modelName := relayInfo.OriginModelName
	textInputTokens := usage.InputTokenDetails.TextTokens
	textOutTokens := usage.OutputTokenDetails.TextTokens
	audioInputTokens := usage.InputTokenDetails.AudioTokens
	audioOutTokens := usage.OutputTokenDetails.AudioTokens
	groupRatio := ratio_setting.GetGroupRatio(relayInfo.UsingGroup)
	modelRatio, _, _ := ratio_setting.GetModelRatio(modelName)

	autoGroup, exists := common.GetContextKey(ctx, constant.ContextKeyAutoGroup)
	if exists {
		groupRatio = ratio_setting.GetGroupRatio(autoGroup.(string))
		logger.LogDebug(ctx, "final group ratio: %f", groupRatio)
		relayInfo.UsingGroup = autoGroup.(string)
	}

	actualGroupRatio := groupRatio
	userGroupRatio, ok := ratio_setting.GetGroupGroupRatio(relayInfo.UserGroup, relayInfo.UsingGroup)
	if ok {
		actualGroupRatio = userGroupRatio
	}

	quotaInfo := QuotaInfo{
		InputDetails: TokenDetails{
			TextTokens:  textInputTokens,
			AudioTokens: audioInputTokens,
		},
		OutputDetails: TokenDetails{
			TextTokens:  textOutTokens,
			AudioTokens: audioOutTokens,
		},
		ModelName:            modelName,
		UsePrice:             relayInfo.UsePrice,
		ModelRatio:           modelRatio,
		GroupRatio:           actualGroupRatio,
		CompletionRatio:      ratio_setting.GetCompletionRatio(modelName),
		AudioRatio:           ratio_setting.GetAudioRatio(modelName),
		AudioCompletionRatio: ratio_setting.GetAudioCompletionRatio(modelName),
	}

	quota, clamp := calculateAudioQuota(quotaInfo)
	noteQuotaClamp(relayInfo, clamp)

	if userQuota < quota {
		return fmt.Errorf("user quota is not enough, user quota: %s, need quota: %s", logger.FormatQuota(userQuota), logger.FormatQuota(quota))
	}

	if !token.UnlimitedQuota && token.RemainQuota < quota {
		return fmt.Errorf("token quota is not enough, token remain quota: %s, need quota: %s", logger.FormatQuota(token.RemainQuota), logger.FormatQuota(quota))
	}

	err = PostConsumeQuota(relayInfo, quota, 0, false)
	if err != nil {
		return err
	}
	logger.LogInfo(ctx, "realtime streaming consume quota success, quota: "+fmt.Sprintf("%d", quota))
	return nil
}

func PostWssConsumeQuota(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, modelName string,
	usage *dto.RealtimeUsage, extraContent string) {

	var tieredResult *billingexpr.TieredResult
	tieredOk, tieredQuota, tieredRes := TryTieredSettle(relayInfo, billingexpr.TokenParams{
		P:   float64(usage.InputTokens),
		C:   float64(usage.OutputTokens),
		Len: float64(usage.InputTokens),
	})
	if tieredOk {
		tieredResult = tieredRes
	}

	useTimeSeconds := time.Now().Unix() - relayInfo.StartTime.Unix()
	textInputTokens := usage.InputTokenDetails.TextTokens
	textOutTokens := usage.OutputTokenDetails.TextTokens

	audioInputTokens := usage.InputTokenDetails.AudioTokens
	audioOutTokens := usage.OutputTokenDetails.AudioTokens

	tokenName := ctx.GetString("token_name")
	completionRatio := ratio_setting.GetCompletionRatio(modelName)
	audioRatio := ratio_setting.GetAudioRatio(modelName)
	audioCompletionRatio := ratio_setting.GetAudioCompletionRatio(modelName)

	modelRatio := relayInfo.PriceData.ModelRatio
	groupRatio := relayInfo.PriceData.GroupRatioInfo.GroupRatio
	modelPrice := relayInfo.PriceData.ModelPrice
	usePrice := relayInfo.PriceData.UsePrice

	quotaInfo := QuotaInfo{
		InputDetails: TokenDetails{
			TextTokens:  textInputTokens,
			AudioTokens: audioInputTokens,
		},
		OutputDetails: TokenDetails{
			TextTokens:  textOutTokens,
			AudioTokens: audioOutTokens,
		},
		ModelName:            modelName,
		UsePrice:             usePrice,
		ModelPrice:           modelPrice,
		ModelRatio:           modelRatio,
		GroupRatio:           groupRatio,
		CompletionRatio:      completionRatio,
		AudioRatio:           audioRatio,
		AudioCompletionRatio: audioCompletionRatio,
	}

	quota := tieredQuota
	if !tieredOk {
		var clamp *common.QuotaClamp
		quota, clamp = calculateAudioQuota(quotaInfo)
		noteQuotaClamp(relayInfo, clamp)
	}

	totalTokens := usage.TotalTokens
	var logContent string
	if !usePrice {
		logContent = fmt.Sprintf("模型倍率 %.2f，补全倍率 %.2f，音频倍率 %.2f，音频补全倍率 %.2f，分组倍率 %.2f",
			modelRatio, completionRatio, audioRatio, audioCompletionRatio, groupRatio)
	} else {
		logContent = fmt.Sprintf("模型价格 %.2f，分组倍率 %.2f", modelPrice, groupRatio)
	}

	// record all the consume log even if quota is 0
	if totalTokens == 0 {
		// in this case, must be some error happened
		// we cannot just return, because we may have to return the pre-consumed quota
		quota = 0
		logContent += "（可能是上游超时）"
		logger.LogError(ctx, fmt.Sprintf("total tokens is 0, cannot consume quota, userId %d, channelId %d, "+
			"tokenId %d, model %s， pre-consumed quota %d", relayInfo.UserId, relayInfo.ChannelId, relayInfo.TokenId, modelName, relayInfo.FinalPreConsumedQuota))
	} else {
		model.UpdateUserUsedQuotaAndRequestCount(relayInfo.UserId, quota)
		model.UpdateChannelUsedQuota(relayInfo.ChannelId, quota)
	}

	if err := SettleBilling(ctx, relayInfo, quota); err != nil {
		logger.LogError(ctx, "error settling billing: "+err.Error())
	}

	logModel := modelName
	if extraContent != "" {
		logContent += ", " + extraContent
	}
	other := GenerateWssOtherInfo(ctx, relayInfo, usage, modelRatio, groupRatio,
		completionRatio, audioRatio, audioCompletionRatio, modelPrice, relayInfo.PriceData.GroupRatioInfo.GroupSpecialRatio)
	if tieredResult != nil {
		InjectTieredBillingInfo(other, relayInfo, tieredResult)
	}
	attachQuotaSaturation(ctx, relayInfo, other)
	model.RecordConsumeLog(ctx, relayInfo.UserId, model.RecordConsumeLogParams{
		ChannelId:        relayInfo.ChannelId,
		PromptTokens:     usage.InputTokens,
		CompletionTokens: usage.OutputTokens,
		ModelName:        logModel,
		TokenName:        tokenName,
		Quota:            quota,
		Content:          logContent,
		TokenId:          relayInfo.TokenId,
		UseTimeSeconds:   int(useTimeSeconds),
		IsStream:         relayInfo.IsStream,
		Group:            relayInfo.UsingGroup,
		Other:            other,
	})
}

func CalcOpenRouterCacheCreateTokens(usage dto.Usage, priceData types.PriceData) int {
	if priceData.CacheCreationRatio == 1 {
		return 0
	}
	quotaPrice := priceData.ModelRatio / common.QuotaPerUnit
	promptCacheCreatePrice := quotaPrice * priceData.CacheCreationRatio
	promptCacheReadPrice := quotaPrice * priceData.CacheRatio
	completionPrice := quotaPrice * priceData.CompletionRatio

	cost, _ := usage.Cost.(float64)
	totalPromptTokens := float64(usage.PromptTokens)
	completionTokens := float64(usage.CompletionTokens)
	promptCacheReadTokens := float64(usage.PromptTokensDetails.CachedTokens)

	return int(math.Round((cost -
		totalPromptTokens*quotaPrice +
		promptCacheReadTokens*(quotaPrice-promptCacheReadPrice) -
		completionTokens*completionPrice) /
		(promptCacheCreatePrice - quotaPrice)))
}

func PostAudioConsumeQuota(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, usage *dto.Usage, extraContent string) {
	if usage == nil {
		usage = &dto.Usage{}
	}
	useTimeSeconds := time.Now().Unix() - relayInfo.StartTime.Unix()
	tokenName := ctx.GetString("token_name")

	quota, quotaInfo, tieredResult, _ := calculateAudioConsumeQuota(ctx, relayInfo, usage)
	modelRatio := quotaInfo.ModelRatio
	groupRatio := quotaInfo.GroupRatio
	modelPrice := quotaInfo.ModelPrice
	usePrice := quotaInfo.UsePrice

	totalTokens := usage.PromptTokens + usage.CompletionTokens
	if totalTokens == 0 {
		totalTokens = usage.TotalTokens
	}
	var logContent string
	if !usePrice {
		logContent = fmt.Sprintf("模型倍率 %.2f，补全倍率 %.2f，音频倍率 %.2f，音频补全倍率 %.2f，分组倍率 %.2f",
			modelRatio, quotaInfo.CompletionRatio, quotaInfo.AudioRatio, quotaInfo.AudioCompletionRatio, groupRatio)
	} else {
		logContent = fmt.Sprintf("模型价格 %.2f，分组倍率 %.2f", modelPrice, groupRatio)
	}

	// record all the consume log even if quota is 0
	if totalTokens == 0 {
		// in this case, must be some error happened
		// we cannot just return, because we may have to return the pre-consumed quota
		quota = 0
		logContent += "（可能是上游超时）"
		logger.LogError(ctx, fmt.Sprintf("total tokens is 0, cannot consume quota, userId %d, channelId %d, "+
			"tokenId %d, model %s， pre-consumed quota %d", relayInfo.UserId, relayInfo.ChannelId, relayInfo.TokenId, relayInfo.OriginModelName, relayInfo.FinalPreConsumedQuota))
	} else {
		model.UpdateUserUsedQuotaAndRequestCount(relayInfo.UserId, quota)
		model.UpdateChannelUsedQuota(relayInfo.ChannelId, quota)
	}

	if err := SettleBilling(ctx, relayInfo, quota); err != nil {
		logger.LogError(ctx, "error settling billing: "+err.Error())
	}

	logModel := relayInfo.OriginModelName
	if extraContent != "" {
		logContent += ", " + extraContent
	}
	logUsage := *usage
	logUsage.PromptTokensDetails.TextTokens = quotaInfo.InputDetails.TextTokens
	logUsage.CompletionTokenDetails.TextTokens = quotaInfo.OutputDetails.TextTokens
	other := GenerateAudioOtherInfo(ctx, relayInfo, &logUsage, modelRatio, groupRatio,
		quotaInfo.CompletionRatio, quotaInfo.AudioRatio, quotaInfo.AudioCompletionRatio, modelPrice, relayInfo.PriceData.GroupRatioInfo.GroupSpecialRatio)
	quotaInfo.addToolCallLogInfo(other)
	if quotaInfo.InputDetails.CachedTokens > 0 {
		other["cache_tokens"] = quotaInfo.InputDetails.CachedTokens
		other["cache_ratio"] = quotaInfo.CacheRatio
	}
	if quotaInfo.InputDetails.CacheCreationTokens > 0 {
		other["cache_creation_tokens"] = quotaInfo.InputDetails.CacheCreationTokens
		other["cache_creation_ratio"] = quotaInfo.CacheCreationRatio
		other["cache_write_tokens"] = quotaInfo.InputDetails.CacheCreationTokens
	}
	if tieredResult != nil {
		InjectTieredBillingInfo(other, relayInfo, tieredResult)
	}
	attachQuotaSaturation(ctx, relayInfo, other)
	model.RecordConsumeLog(ctx, relayInfo.UserId, model.RecordConsumeLogParams{
		ChannelId:        relayInfo.ChannelId,
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
		ModelName:        logModel,
		TokenName:        tokenName,
		Quota:            quota,
		Content:          logContent,
		TokenId:          relayInfo.TokenId,
		UseTimeSeconds:   int(useTimeSeconds),
		IsStream:         relayInfo.IsStream,
		Group:            relayInfo.UsingGroup,
		Other:            other,
	})
	gopool.Go(func() {
		perfmetrics.RecordRelaySample(relayInfo, true, int64(usage.CompletionTokens))
	})
}

func PreConsumeTokenQuota(relayInfo *relaycommon.RelayInfo, quota int) error {
	if quota < 0 {
		return errors.New("quota 不能为负数！")
	}
	if relayInfo.IsPlayground {
		return nil
	}
	//if relayInfo.TokenUnlimited {
	//	return nil
	//}
	token, err := model.GetTokenByKey(relayInfo.TokenKey, false)
	if err != nil {
		return err
	}
	if !relayInfo.TokenUnlimited && token.RemainQuota < quota {
		return fmt.Errorf("token quota is not enough, token remain quota: %s, need quota: %s", logger.FormatQuota(token.RemainQuota), logger.FormatQuota(quota))
	}
	err = model.DecreaseTokenQuota(relayInfo.TokenId, relayInfo.TokenKey, quota)
	if err != nil {
		return err
	}
	return nil
}

func PostConsumeQuota(relayInfo *relaycommon.RelayInfo, quota int, preConsumedQuota int, sendEmail bool) (err error) {

	// 1) Consume from wallet quota OR subscription item
	if relayInfo != nil && relayInfo.BillingSource == BillingSourceSubscription {
		if relayInfo.SubscriptionId == 0 {
			return errors.New("subscription id is missing")
		}
		delta := int64(quota)
		if delta != 0 {
			if err := model.PostConsumeUserSubscriptionDelta(relayInfo.SubscriptionId, delta); err != nil {
				return err
			}
			relayInfo.SubscriptionPostDelta += delta
		}
	} else {
		// Wallet
		if quota > 0 {
			err = model.DecreaseUserQuota(relayInfo.UserId, quota, false)
		} else {
			err = model.IncreaseUserQuota(relayInfo.UserId, -quota, false)
		}
		if err != nil {
			return err
		}
	}

	if !relayInfo.IsPlayground {
		if quota > 0 {
			err = model.DecreaseTokenQuota(relayInfo.TokenId, relayInfo.TokenKey, quota)
		} else {
			err = model.IncreaseTokenQuota(relayInfo.TokenId, relayInfo.TokenKey, -quota)
		}
		if err != nil {
			return err
		}
	}

	if sendEmail {
		if (quota + preConsumedQuota) != 0 {
			checkAndSendQuotaNotify(relayInfo, quota, preConsumedQuota)
		}
	}

	return nil
}

func quotaWarningThresholdQuota(userSetting dto.UserSetting) int {
	if userSetting.QuotaWarningThreshold <= 0 {
		return common.QuotaRemindThreshold
	}
	if userSetting.QuotaWarningThresholdUnit != dto.QuotaWarningThresholdUnitAmount {
		return int(userSetting.QuotaWarningThreshold)
	}
	return quotaWarningAmountToQuota(userSetting.QuotaWarningThreshold)
}

func quotaWarningAmountToQuota(amount float64) int {
	if amount <= 0 || common.QuotaPerUnit <= 0 {
		return 0
	}
	rate := 1.0
	switch operation_setting.GetQuotaDisplayType() {
	case operation_setting.QuotaDisplayTypeCNY:
		rate = operation_setting.USDExchangeRate
	case operation_setting.QuotaDisplayTypeCustom:
		rate = operation_setting.GetGeneralSetting().CustomCurrencyExchangeRate
	case operation_setting.QuotaDisplayTypeTokens:
		return int(math.Round(amount))
	}
	if rate <= 0 {
		rate = 1
	}
	return int(math.Round(amount / rate * common.QuotaPerUnit))
}

func quotaWarningAlreadySent(userSetting dto.UserSetting, threshold int, remainingBefore int64, subscription bool) bool {
	if threshold <= 0 {
		return true
	}
	if remainingBefore >= int64(threshold) {
		return false
	}
	if subscription {
		return userSetting.SubscriptionWarningNotifiedThreshold == threshold
	}
	return userSetting.QuotaWarningNotifiedThreshold == threshold
}

func markQuotaWarningSent(userId int, threshold int, subscription bool) bool {
	marked, err := model.UpdateUserQuotaWarningNotifiedThreshold(userId, threshold, subscription)
	if err != nil {
		common.SysError(fmt.Sprintf("failed to update quota warning state for user %d: %s", userId, err.Error()))
	}
	return marked
}

func checkAndSendQuotaNotify(relayInfo *relaycommon.RelayInfo, quota int, preConsumedQuota int) {
	gopool.Go(func() {
		if relayInfo == nil {
			return
		}
		userSetting := relayInfo.UserSetting
		threshold := quotaWarningThresholdQuota(userSetting)

		//noMoreQuota := userCache.Quota-(quota+preConsumedQuota) <= 0
		consumeQuota := quota + preConsumedQuota
		if consumeQuota <= 0 {
			return
		}
		remaining := relayInfo.UserQuota - consumeQuota
		if remaining < threshold && !quotaWarningAlreadySent(userSetting, threshold, int64(relayInfo.UserQuota), false) {
			if !markQuotaWarningSent(relayInfo.UserId, threshold, false) {
				return
			}
			prompt := "您的余额即将用尽"
			topUpLink := PaymentReturnURL("/console/topup")

			// 根据通知方式生成不同的内容格式
			var content string
			var values []interface{}

			notifyType := userSetting.NotifyType
			if notifyType == "" {
				notifyType = dto.NotifyTypeEmail
			}

			if notifyType == dto.NotifyTypeBark {
				// Bark推送使用简短文本，不支持HTML
				content = "{{value}}，剩余余额：{{value}}，请及时充值"
				values = []interface{}{prompt, logger.FormatQuota(remaining)}
			} else if notifyType == dto.NotifyTypeGotify {
				content = "{{value}}，当前剩余余额为 {{value}}，请及时充值。"
				values = []interface{}{prompt, logger.FormatQuota(remaining)}
			} else {
				// 默认内容格式，适用于Email和Webhook（支持HTML）
				content = "{{value}}，当前剩余余额为 {{value}}，为了不影响您的使用，请及时充值。<br/>充值链接：<a href='{{value}}'>{{value}}</a>"
				values = []interface{}{prompt, logger.FormatQuota(remaining), topUpLink, topUpLink}
			}

			err := NotifyUser(relayInfo.UserId, relayInfo.UserEmail, relayInfo.UserSetting, dto.NewNotify(dto.NotifyTypeQuotaExceed, prompt, content, values))
			if err != nil {
				common.SysError(fmt.Sprintf("failed to send quota notify to user %d: %s", relayInfo.UserId, err.Error()))
				return
			}
		}
	})
}

func checkAndSendSubscriptionQuotaNotify(relayInfo *relaycommon.RelayInfo) {
	gopool.Go(func() {
		if relayInfo == nil {
			return
		}
		if relayInfo.SubscriptionId == 0 || relayInfo.SubscriptionAmountTotal <= 0 {
			return
		}

		userSetting := relayInfo.UserSetting
		threshold := quotaWarningThresholdQuota(userSetting)

		usedAfter := relayInfo.SubscriptionAmountUsedAfterPreConsume + relayInfo.SubscriptionPostDelta
		remaining := relayInfo.SubscriptionAmountTotal - usedAfter
		if remaining >= int64(threshold) {
			return
		}
		remainingBefore := relayInfo.SubscriptionAmountTotal - relayInfo.SubscriptionAmountUsedAfterPreConsume
		if quotaWarningAlreadySent(userSetting, threshold, remainingBefore, true) {
			return
		}
		if !markQuotaWarningSent(relayInfo.UserId, threshold, true) {
			return
		}

		prompt := "您的订阅余额即将用尽"
		topUpLink := PaymentReturnURL("/console/topup")

		var content string
		var values []interface{}
		notifyType := userSetting.NotifyType
		if notifyType == "" {
			notifyType = dto.NotifyTypeEmail
		}

		if notifyType == dto.NotifyTypeBark {
			content = "{{value}}，剩余余额：{{value}}，请及时充值"
			values = []interface{}{prompt, logger.FormatQuota(int(remaining))}
		} else if notifyType == dto.NotifyTypeGotify {
			content = "{{value}}，当前剩余余额为 {{value}}，请及时充值。"
			values = []interface{}{prompt, logger.FormatQuota(int(remaining))}
		} else {
			content = "{{value}}，当前剩余余额为 {{value}}，为了不影响您的使用，请及时充值。<br/>充值链接：<a href='{{value}}'>{{value}}</a>"
			values = []interface{}{prompt, logger.FormatQuota(int(remaining)), topUpLink, topUpLink}
		}

		if err := NotifyUser(relayInfo.UserId, relayInfo.UserEmail, relayInfo.UserSetting, dto.NewNotify(dto.NotifyTypeQuotaExceed, prompt, content, values)); err != nil {
			common.SysError(fmt.Sprintf("failed to send subscription quota notify to user %d: %s", relayInfo.UserId, err.Error()))
			return
		}
	})
}
