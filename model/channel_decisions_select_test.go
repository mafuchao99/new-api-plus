package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGeminiDecisionsChannelSelectionMixedProvidersCacheAndDB(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Channel{}, &Ability{}))

	highPrio := int64(10)
	lowPrio := int64(5)
	weight := uint(10)

	openaiCh := &Channel{
		Id:       1,
		Type:     constant.ChannelTypeOpenAI,
		Name:     "openai-high",
		Status:   common.ChannelStatusEnabled,
		Models:   "gemini-decision-2",
		Group:    "default",
		Priority: &highPrio,
		Weight:   &weight,
	}
	vertexCh := &Channel{
		Id:       2,
		Type:     constant.ChannelTypeVertexAi,
		Name:     "vertex-high",
		Status:   common.ChannelStatusEnabled,
		Models:   "gemini-decision-2",
		Group:    "default",
		Priority: &highPrio,
		Weight:   &weight,
	}
	geminiCh := &Channel{
		Id:       3,
		Type:     constant.ChannelTypeGemini,
		Name:     "gemini-low",
		Status:   common.ChannelStatusEnabled,
		Models:   "gemini-decision-2",
		Group:    "default",
		Priority: &lowPrio,
		Weight:   &weight,
	}

	for _, ch := range []*Channel{openaiCh, vertexCh, geminiCh} {
		require.NoError(t, db.Create(ch).Error)
		require.NoError(t, db.Create(&Ability{
			Group:     "default",
			Model:     "gemini-decision-2",
			ChannelId: ch.Id,
			Enabled:   true,
			Priority:  ch.Priority,
			Weight:    *ch.Weight,
		}).Error)
	}

	prevDB := DB
	prevMemCache := common.MemoryCacheEnabled
	DB = db
	t.Cleanup(func() {
		DB = prevDB
		common.MemoryCacheEnabled = prevMemCache
	})

	// 1. Memory cache disabled (DB path): lower-priority Gemini channel must not be shadowed
	// by higher-priority OpenAI/Vertex channels on /v1beta/decisions.
	common.MemoryCacheEnabled = false
	for i := 0; i < 10; i++ {
		selected, err := GetRandomSatisfiedChannelWithFilter("default", "gemini-decision-2", 0, "/v1beta/decisions", nil)
		require.NoError(t, err)
		require.NotNil(t, selected)
		assert.Equal(t, geminiCh.Id, selected.Id)
	}

	// Non-decisions path must still select from the higher-priority tier (OpenAI or Vertex).
	selectedOther, err := GetRandomSatisfiedChannelWithFilter("default", "gemini-decision-2", 0, "/v1/chat/completions", nil)
	require.NoError(t, err)
	require.NotNil(t, selectedOther)
	assert.Contains(t, []int{openaiCh.Id, vertexCh.Id}, selectedOther.Id)

	// 2. Memory cache enabled: InitChannelCache + cached filtering must select ONLY Gemini on Decisions.
	common.MemoryCacheEnabled = true
	InitChannelCache()
	for i := 0; i < 10; i++ {
		selected, err := GetRandomSatisfiedChannelWithFilter("default", "gemini-decision-2", 0, "/v1beta/decisions", nil)
		require.NoError(t, err)
		require.NotNil(t, selected)
		assert.Equal(t, geminiCh.Id, selected.Id)
	}
	for i := 0; i < 10; i++ {
		selected, err := GetRandomSatisfiedChannelWithFilter("default", "gemini-decision-2", 0, "/v1/decisions?key=sk-test", nil)
		require.NoError(t, err)
		require.NotNil(t, selected)
		assert.Equal(t, geminiCh.Id, selected.Id)
	}

	// 3. DB lookup failure during Decisions eligibility filtering must fail closed (never select OpenAI).
	common.MemoryCacheEnabled = false
	require.NoError(t, db.Migrator().DropTable(&Channel{}))
	selectedOnErr, err := GetChannelWithFilter("default", "gemini-decision-2", 0, "/v1beta/decisions", nil)
	require.Error(t, err)
	assert.Nil(t, selectedOnErr)
}
