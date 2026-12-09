package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannelSearchMatchesNameCaseInsensitively(t *testing.T) {
	truncateTables(t)
	// Exercise case-sensitive LIKE so SQLite's default does not mask regressions.
	require.NoError(t, DB.Exec("PRAGMA case_sensitive_like = ON").Error)
	t.Cleanup(func() {
		require.NoError(t, DB.Exec("PRAGMA case_sensitive_like = OFF").Error)
	})
	channels := []Channel{
		{Name: "Alpha-GPT", Key: "test-alpha", BaseURL: common.GetPointer("https://Api.Alpha.Example"), Models: "GPT-4o,Claude-3.5", Tag: common.GetPointer("alpha")},
		{Name: "Beta-gpt", Key: "test-beta", BaseURL: common.GetPointer("https://api.beta.example"), Models: "gpt-4o-mini", Tag: common.GetPointer("beta")},
		{Name: "Unrelated", Key: "test-other", BaseURL: common.GetPointer("https://api.other.example"), Models: "llama-3", Tag: common.GetPointer("other")},
	}
	require.NoError(t, DB.Create(&channels).Error)

	// Match name and model case-insensitively.
	results, err := SearchChannels("-GpT", "", "GpT-4O", true)
	require.NoError(t, err)
	require.Len(t, results, 2)
	assert.Equal(t, channels[1].Id, results[0].Id)
	assert.Equal(t, channels[0].Id, results[1].Id)

	// Match base_url and model case-insensitively.
	urlResults, err := SearchChannels("api.ALPHA.example", "", "cLaUdE-3.5", true)
	require.NoError(t, err)
	require.Len(t, urlResults, 1)
	assert.Equal(t, channels[0].Id, urlResults[0].Id)

	tags, err := SearchTags("-GpT", "", "GpT-4O", true)
	require.NoError(t, err)
	assert.ElementsMatch(t, []*string{channels[0].Tag, channels[1].Tag}, tags)

	urlTags, err := SearchTags("API.BETA", "", "GPT-4O-MINI", true)
	require.NoError(t, err)
	assert.ElementsMatch(t, []*string{channels[1].Tag}, urlTags)
}
