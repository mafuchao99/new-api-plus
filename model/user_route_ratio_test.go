package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupUserRouteRatioTestDB(t *testing.T) {
	t.Helper()
	truncateTables(t)
	require.NoError(t, DB.AutoMigrate(&RouteLine{}, &UserRouteRatio{}, &UserRouteRatioMeta{}))
	require.NoError(t, DB.Exec("DELETE FROM user_route_ratios").Error)
	require.NoError(t, DB.Exec("DELETE FROM user_route_ratio_metas").Error)
	require.NoError(t, DB.Exec("DELETE FROM route_lines").Error)
	require.NoError(t, DB.Exec("DELETE FROM users").Error)
}

func TestUserRouteRatioPrecedenceAndZeroValue(t *testing.T) {
	setupUserRouteRatioTestDB(t)

	defaultRatio := 1.2
	line1 := RouteLine{Code: "claude-fast", Name: "Claude Fast", DefaultRatio: &defaultRatio, Enabled: true}
	line2 := RouteLine{Code: "openai-direct", Name: "OpenAI Direct", DefaultRatio: &defaultRatio, Enabled: true}
	require.NoError(t, DB.Create(&line1).Error)
	require.NoError(t, DB.Create(&line2).Error)

	global := 0.8
	require.NoError(t, SaveUserRouteRatios(101, UserRouteRatioInput{
		GlobalRatio: &global,
		LineOverrides: map[int]float64{
			line1.Id: 0,
		},
		Remark: "VIP contract",
	}))

	// Explicit 0 line override beats global fallback
	factor, source, err := ResolveUserRouteLineFactor(101, line1.Id)
	require.NoError(t, err)
	assert.Equal(t, 0.0, factor)
	assert.Equal(t, UserRouteRatioSourceLine, source)

	// Unoverridden line falls back to global ratio
	factor, source, err = ResolveUserRouteLineFactor(101, line2.Id)
	require.NoError(t, err)
	assert.InDelta(t, 0.8, factor, 1e-9)
	assert.Equal(t, UserRouteRatioSourceGlobal, source)

	// Unconfigured user gets default 1.0 with empty source
	factor, source, err = ResolveUserRouteLineFactor(999, line1.Id)
	require.NoError(t, err)
	assert.Equal(t, 1.0, factor)
	assert.Equal(t, "", source)

	profile, err := GetUserRouteRatioProfile(101)
	require.NoError(t, err)
	require.NotNil(t, profile.GlobalRatio)
	assert.InDelta(t, 0.8, *profile.GlobalRatio, 1e-9)
	assert.Equal(t, 0.0, profile.LineOverrides[line1.Id])
	assert.Equal(t, "VIP contract", profile.Remark)

	// Clearing all ratios resets cleanly
	require.NoError(t, SaveUserRouteRatios(101, UserRouteRatioInput{}))
	factor, source, err = ResolveUserRouteLineFactor(101, line1.Id)
	require.NoError(t, err)
	assert.Equal(t, 1.0, factor)
	assert.Equal(t, "", source)
}

func TestSearchUsersRouteRatioFilterAndSummary(t *testing.T) {
	setupUserRouteRatioTestDB(t)

	defaultRatio := 0.5
	line := RouteLine{Code: "claude-pro", Name: "Claude Pro", DefaultRatio: &defaultRatio, Enabled: true}
	require.NoError(t, DB.Create(&line).Error)

	users := []User{
		{Id: 1, Username: "alice", Password: "pw", AffCode: "aff1", Status: common.UserStatusEnabled, Group: "default"},
		{Id: 2, Username: "bob", Password: "pw", AffCode: "aff2", Status: common.UserStatusEnabled, Group: "default"},
		{Id: 3, Username: "carol", Password: "pw", AffCode: "aff3", Status: common.UserStatusEnabled, Group: "default"},
		{Id: 4, Username: "dave", Password: "pw", AffCode: "aff4", Status: common.UserStatusEnabled, Group: "default"},
	}
	for i := range users {
		require.NoError(t, DB.Create(&users[i]).Error)
	}

	global08 := 0.8
	global12 := 1.2
	require.NoError(t, SaveUserRouteRatios(1, UserRouteRatioInput{
		GlobalRatio:   &global08,
		LineOverrides: map[int]float64{line.Id: 0.6},
		Remark:        "VIP",
	}))
	require.NoError(t, SaveUserRouteRatios(2, UserRouteRatioInput{
		GlobalRatio: &global12,
	}))
	require.NoError(t, SaveUserRouteRatios(3, UserRouteRatioInput{
		LineOverrides: map[int]float64{line.Id: 0.75},
	}))

	cases := []struct {
		filter      string
		expectedIDs []int
	}{
		{UserRouteRatioFilterConfigured, []int{3, 2, 1}},
		{UserRouteRatioFilterGlobal, []int{2, 1}},
		{UserRouteRatioFilterLineOverride, []int{3, 1}},
		{UserRouteRatioFilterDefault, []int{4}},
	}
	for _, tc := range cases {
		t.Run(tc.filter, func(t *testing.T) {
			got, total, err := SearchUsers("", "", nil, nil, tc.filter, 0, 20)
			require.NoError(t, err)
			assert.Equal(t, int64(len(tc.expectedIDs)), total)
			ids := make([]int, 0, len(got))
			for _, u := range got {
				ids = append(ids, u.Id)
			}
			assert.Equal(t, tc.expectedIDs, ids)
		})
	}

	got, _, err := SearchUsers("", "", nil, nil, "", 0, 20)
	require.NoError(t, err)
	require.NoError(t, AttachUserRouteRatioSummaries(got))

	byId := make(map[int]*User, len(got))
	for _, u := range got {
		byId[u.Id] = u
	}

	require.NotNil(t, byId[1].RouteRatioSummary)
	require.NotNil(t, byId[1].RouteRatioSummary.GlobalRatio)
	assert.InDelta(t, 0.8, *byId[1].RouteRatioSummary.GlobalRatio, 1e-9)
	assert.Equal(t, "VIP", byId[1].RouteRatioSummary.Remark)
	require.Len(t, byId[1].RouteRatioSummary.Overrides, 1)
	assert.Equal(t, "Claude Pro", byId[1].RouteRatioSummary.Overrides[0].RouteLineName)
	assert.InDelta(t, 0.5, byId[1].RouteRatioSummary.Overrides[0].RouteLineDefaultRatio, 1e-9)
	assert.InDelta(t, 0.6, byId[1].RouteRatioSummary.Overrides[0].Ratio, 1e-9)

	assert.Nil(t, byId[4].RouteRatioSummary)
}
