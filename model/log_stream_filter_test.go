package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdminLogQueriesFilterStreamMode(t *testing.T) {
	truncateTables(t)

	now := common.GetTimestamp()
	logs := []Log{
		{Type: LogTypeConsume, CreatedAt: now - 2, ModelName: "target-model", TokenId: 1, Quota: 10, PromptTokens: 1},
		{Type: LogTypeConsume, CreatedAt: now - 1, ModelName: "target-model", TokenId: 1, Quota: 20, PromptTokens: 2, IsStream: true},
		{Type: LogTypeConsume, CreatedAt: now, ModelName: "target-model", TokenId: 1, Quota: 30, PromptTokens: 3},
		{Type: LogTypeConsume, CreatedAt: now, ModelName: "other-model", TokenId: 1, Quota: 100, PromptTokens: 10},
	}
	require.NoError(t, LOG_DB.Create(&logs).Error)
	require.NoError(t, LOG_DB.Model(&Log{}).Where("id IN ?", []int{logs[2].Id, logs[3].Id}).Update("is_stream", nil).Error)

	stream, nonStream := true, false
	for _, tt := range []struct {
		name       string
		isStream   *bool
		firstLogID int
		requests   int
		quota      int
		tokens     int
	}{
		{name: "all", firstLogID: logs[2].Id, requests: 3, quota: 60, tokens: 6},
		{name: "stream", isStream: &stream, firstLogID: logs[1].Id, requests: 1, quota: 20, tokens: 2},
		{name: "non-stream including older rows", isStream: &nonStream, firstLogID: logs[2].Id, requests: 2, quota: 40, tokens: 4},
	} {
		t.Run(tt.name, func(t *testing.T) {
			page, total, err := GetAllLogs(LogTypeConsume, 0, 0, "target-model", "", "", 0, 1, 0, "", "", "", tt.isStream)
			require.NoError(t, err)
			require.Len(t, page, 1)
			assert.EqualValues(t, tt.requests, total)
			assert.Equal(t, tt.firstLogID, page[0].Id)

			stat, err := SumUsedQuota(LogTypeConsume, 0, 0, "target-model", "", "", 0, "", tt.isStream)
			require.NoError(t, err)
			assert.Equal(t, Stat{Quota: tt.quota, Rpm: tt.requests, Tpm: tt.tokens}, stat)

			keyStats, err := GetTokenUsageStats(TokenUsageStatQuery{
				LogType:   LogTypeConsume,
				ModelName: "target-model",
				IsStream:  tt.isStream,
			})
			require.NoError(t, err)
			require.Len(t, keyStats, 1)
			assert.EqualValues(t, tt.requests, keyStats[0].Requests)
			assert.EqualValues(t, tt.quota, keyStats[0].Quota)
		})
	}
}
