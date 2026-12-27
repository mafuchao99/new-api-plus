package model

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

func IsChannelEnabledForGroupModel(group string, modelName string, channelID int) bool {
	if group == "" || modelName == "" || channelID <= 0 {
		return false
	}
	if !common.MemoryCacheEnabled {
		return isChannelEnabledForGroupModelDB(group, modelName, channelID)
	}

	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	if group2model2channels == nil {
		return false
	}

	if isChannelIDInList(group2model2channels[group][modelName], channelID) {
		return true
	}
	normalized := ratio_setting.FormatMatchingModelName(modelName)
	if normalized != "" && normalized != modelName {
		return isChannelIDInList(group2model2channels[group][normalized], channelID)
	}
	return false
}

func IsChannelEnabledForAnyGroupModel(groups []string, modelName string, channelID int) bool {
	if len(groups) == 0 {
		return false
	}
	for _, g := range groups {
		if IsChannelEnabledForGroupModel(g, modelName, channelID) {
			return true
		}
	}
	return false
}

func ChannelSupportsModelName(channel *Channel, modelName string) bool {
	if channel == nil {
		return false
	}
	modelName = strings.TrimSpace(modelName)
	if modelName == "" {
		return false
	}
	normalizedModelName := ratio_setting.FormatMatchingModelName(modelName)
	for _, channelModel := range channel.GetModels() {
		channelModel = strings.TrimSpace(channelModel)
		if channelModel == "" {
			continue
		}
		if channelModel == modelName || channelModel == normalizedModelName {
			return true
		}
	}
	return false
}

func isDecisionsRequestPath(requestPath string) bool {
	if idx := strings.IndexByte(requestPath, '?'); idx >= 0 {
		requestPath = requestPath[:idx]
	}
	return requestPath == "/v1beta/decisions" || requestPath == "/v1/decisions"
}

func ChannelSupportsRequestPath(channel *Channel, requestPath string) bool {
	if channel == nil {
		return false
	}
	if requestPath == "" {
		return true
	}
	if isDecisionsRequestPath(requestPath) {
		return channel.Type == constant.ChannelTypeGemini
	}
	if channel.Type != constant.ChannelTypeAdvancedCustom {
		return true
	}
	config := channel.GetOtherSettings().AdvancedCustom
	return config != nil && config.SupportsPath(requestPath)
}

// ChannelSupportsResponsesWebSocket reports whether a channel is opted in to
// and capable of serving the /v1/responses WebSocket relay protocol.
func ChannelSupportsResponsesWebSocket(channel *Channel, requestPath string) bool {
	if channel == nil || !channel.GetSetting().ResponsesWebSocketEnabled {
		return false
	}
	switch channel.Type {
	case constant.ChannelTypeOpenAI, constant.ChannelTypeAzure, constant.ChannelTypeCodex:
		return true
	case constant.ChannelTypeAdvancedCustom:
		return ChannelSupportsRequestPath(channel, requestPath)
	default:
		return false
	}
}

func isChannelEnabledForGroupModelDB(group string, modelName string, channelID int) bool {
	var count int64
	err := DB.Model(&Ability{}).
		Where(commonGroupCol+" = ? and model = ? and channel_id = ? and enabled = ?", group, modelName, channelID, true).
		Count(&count).Error
	if err == nil && count > 0 {
		return true
	}
	normalized := ratio_setting.FormatMatchingModelName(modelName)
	if normalized == "" || normalized == modelName {
		return false
	}
	count = 0
	err = DB.Model(&Ability{}).
		Where(commonGroupCol+" = ? and model = ? and channel_id = ? and enabled = ?", group, normalized, channelID, true).
		Count(&count).Error
	return err == nil && count > 0
}

func isChannelIDInList(list []int, channelID int) bool {
	for _, id := range list {
		if id == channelID {
			return true
		}
	}
	return false
}
