package model

import (
	"errors"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
)

const (
	UserRouteRatioSourceGlobal = "global"
	UserRouteRatioSourceLine   = "line"

	UserRouteRatioFilterConfigured   = "configured"
	UserRouteRatioFilterGlobal       = "global"
	UserRouteRatioFilterLineOverride = "line_override"
	UserRouteRatioFilterDefault      = "default"
)

type UserRouteRatio struct {
	Id          int       `json:"id"`
	UserId      int       `json:"user_id" gorm:"index;not null;uniqueIndex:idx_user_route_ratio"`
	RouteLineId int       `json:"route_line_id" gorm:"index;not null;uniqueIndex:idx_user_route_ratio"`
	Ratio       float64   `json:"ratio" gorm:"not null"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (UserRouteRatio) TableName() string {
	return "user_route_ratios"
}

type UserRouteRatioMeta struct {
	Id        int       `json:"id"`
	UserId    int       `json:"user_id" gorm:"uniqueIndex;not null"`
	Remark    string    `json:"remark" gorm:"type:varchar(255)"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (UserRouteRatioMeta) TableName() string {
	return "user_route_ratio_metas"
}

type UserRouteRatioOverrideItem struct {
	RouteLineId           int     `json:"route_line_id"`
	RouteLineName         string  `json:"route_line_name,omitempty"`
	RouteLineDefaultRatio float64 `json:"route_line_default_ratio,omitempty"`
	Ratio                 float64 `json:"ratio"`
}

type UserRouteRatioSummary struct {
	GlobalRatio *float64                     `json:"global_ratio,omitempty"`
	Overrides   []UserRouteRatioOverrideItem `json:"overrides,omitempty"`
	Remark      string                       `json:"remark,omitempty"`
}

type UserRouteRatioInput struct {
	GlobalRatio   *float64
	LineOverrides map[int]float64
	Remark        string
}

type UserRouteRatioProfile struct {
	GlobalRatio   *float64
	LineOverrides map[int]float64
	Remark        string
}

func (p *UserRouteRatioProfile) FactorForLine(routeLineId int) (float64, string) {
	if p == nil {
		return 1.0, ""
	}
	if routeLineId > 0 && p.LineOverrides != nil {
		if ratio, ok := p.LineOverrides[routeLineId]; ok && isValidUserRouteRatio(ratio) {
			return ratio, UserRouteRatioSourceLine
		}
	}
	if p.GlobalRatio != nil && isValidUserRouteRatio(*p.GlobalRatio) {
		return *p.GlobalRatio, UserRouteRatioSourceGlobal
	}
	return 1.0, ""
}

func isValidUserRouteRatio(ratio float64) bool {
	return !math.IsNaN(ratio) && !math.IsInf(ratio, 0) && ratio >= 0
}

func GetUserRouteRatioProfile(userId int) (*UserRouteRatioProfile, error) {
	profile := &UserRouteRatioProfile{
		LineOverrides: make(map[int]float64),
	}
	if userId <= 0 {
		return profile, nil
	}

	rows := make([]UserRouteRatio, 0)
	if err := DB.Where("user_id = ?", userId).Order("route_line_id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if !isValidUserRouteRatio(row.Ratio) {
			continue
		}
		if row.RouteLineId == 0 {
			val := row.Ratio
			profile.GlobalRatio = &val
		} else if row.RouteLineId > 0 {
			profile.LineOverrides[row.RouteLineId] = row.Ratio
		}
	}

	meta := UserRouteRatioMeta{}
	err := DB.Where("user_id = ?", userId).First(&meta).Error
	if err == nil {
		profile.Remark = meta.Remark
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return profile, nil
}

func ResolveUserRouteLineFactor(userId int, routeLineId int) (float64, string, error) {
	if userId <= 0 || routeLineId <= 0 {
		return 1.0, "", nil
	}

	rows := make([]UserRouteRatio, 0, 2)
	if err := DB.
		Where("user_id = ? AND route_line_id IN ?", userId, []int{0, routeLineId}).
		Find(&rows).Error; err != nil {
		return 1.0, "", err
	}
	var globalVal *float64
	for _, row := range rows {
		if !isValidUserRouteRatio(row.Ratio) {
			continue
		}
		if row.RouteLineId == routeLineId {
			return row.Ratio, UserRouteRatioSourceLine, nil
		}
		if row.RouteLineId == 0 {
			val := row.Ratio
			globalVal = &val
		}
	}
	if globalVal != nil {
		return *globalVal, UserRouteRatioSourceGlobal, nil
	}
	return 1.0, "", nil
}

func SaveUserRouteRatios(userId int, input UserRouteRatioInput) error {
	if userId <= 0 {
		return errors.New("invalid user id")
	}
	if input.GlobalRatio != nil && !isValidUserRouteRatio(*input.GlobalRatio) {
		return errors.New("global ratio must be greater than or equal to 0")
	}
	remark := strings.TrimSpace(input.Remark)
	if utf8.RuneCountInString(remark) > 255 {
		return errors.New("remark is too long")
	}

	records := make([]UserRouteRatio, 0, len(input.LineOverrides)+1)
	if input.GlobalRatio != nil {
		records = append(records, UserRouteRatio{
			UserId:      userId,
			RouteLineId: 0,
			Ratio:       *input.GlobalRatio,
		})
	}
	lineIds := make([]int, 0, len(input.LineOverrides))
	for lineId, ratio := range input.LineOverrides {
		if lineId <= 0 {
			return errors.New("invalid route line id")
		}
		if !isValidUserRouteRatio(ratio) {
			return errors.New("route line ratio must be greater than or equal to 0")
		}
		lineIds = append(lineIds, lineId)
	}
	sort.Ints(lineIds)
	for _, lineId := range lineIds {
		records = append(records, UserRouteRatio{
			UserId:      userId,
			RouteLineId: lineId,
			Ratio:       input.LineOverrides[lineId],
		})
	}

	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userId).Delete(&UserRouteRatio{}).Error; err != nil {
			return err
		}
		if len(records) > 0 {
			if err := tx.Create(&records).Error; err != nil {
				return err
			}
		}

		if err := tx.Where("user_id = ?", userId).Delete(&UserRouteRatioMeta{}).Error; err != nil {
			return err
		}
		if remark != "" && len(records) > 0 {
			if err := tx.Create(&UserRouteRatioMeta{
				UserId: userId,
				Remark: remark,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func AttachUserRouteRatioSummaries(users []*User) error {
	if len(users) == 0 {
		return nil
	}
	userIds := make([]int, 0, len(users))
	for _, u := range users {
		if u != nil && u.Id > 0 {
			userIds = append(userIds, u.Id)
		}
	}
	if len(userIds) == 0 {
		return nil
	}

	rows := make([]UserRouteRatio, 0)
	if err := DB.
		Where("user_id IN ?", userIds).
		Order("user_id ASC").
		Order("route_line_id ASC").
		Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}

	metas := make([]UserRouteRatioMeta, 0)
	if err := DB.Where("user_id IN ?", userIds).Find(&metas).Error; err != nil {
		return err
	}
	remarkByUser := make(map[int]string, len(metas))
	for _, meta := range metas {
		remarkByUser[meta.UserId] = meta.Remark
	}

	lineIdSet := make(map[int]struct{})
	for _, row := range rows {
		if row.RouteLineId > 0 {
			lineIdSet[row.RouteLineId] = struct{}{}
		}
	}
	lineById := make(map[int]RouteLine, len(lineIdSet))
	if len(lineIdSet) > 0 {
		lineIds := make([]int, 0, len(lineIdSet))
		for id := range lineIdSet {
			lineIds = append(lineIds, id)
		}
		lines := make([]RouteLine, 0, len(lineIds))
		if err := DB.Select("id", "name", "default_ratio").Where("id IN ?", lineIds).Find(&lines).Error; err != nil {
			return err
		}
		for _, line := range lines {
			lineById[line.Id] = line
		}
	}

	summaryByUser := make(map[int]*UserRouteRatioSummary)
	for _, row := range rows {
		summary, ok := summaryByUser[row.UserId]
		if !ok {
			summary = &UserRouteRatioSummary{
				Remark: remarkByUser[row.UserId],
			}
			summaryByUser[row.UserId] = summary
		}
		if row.RouteLineId == 0 {
			val := row.Ratio
			summary.GlobalRatio = &val
			continue
		}
		line := lineById[row.RouteLineId]
		defaultRatio := 1.0
		if line.DefaultRatio != nil {
			defaultRatio = *line.DefaultRatio
		}
		summary.Overrides = append(summary.Overrides, UserRouteRatioOverrideItem{
			RouteLineId:           row.RouteLineId,
			RouteLineName:         line.Name,
			RouteLineDefaultRatio: defaultRatio,
			Ratio:                 row.Ratio,
		})
	}

	for _, u := range users {
		if u == nil {
			continue
		}
		if summary, ok := summaryByUser[u.Id]; ok {
			u.RouteRatioSummary = summary
		}
	}
	return nil
}

func applyUserRouteRatioFilter(query *gorm.DB, filter string) *gorm.DB {
	switch strings.TrimSpace(filter) {
	case UserRouteRatioFilterConfigured:
		return query.Where("EXISTS (SELECT 1 FROM user_route_ratios WHERE user_route_ratios.user_id = users.id)")
	case UserRouteRatioFilterGlobal:
		return query.Where("EXISTS (SELECT 1 FROM user_route_ratios WHERE user_route_ratios.user_id = users.id AND user_route_ratios.route_line_id = 0)")
	case UserRouteRatioFilterLineOverride:
		return query.Where("EXISTS (SELECT 1 FROM user_route_ratios WHERE user_route_ratios.user_id = users.id AND user_route_ratios.route_line_id > 0)")
	case UserRouteRatioFilterDefault:
		return query.Where("NOT EXISTS (SELECT 1 FROM user_route_ratios WHERE user_route_ratios.user_id = users.id)")
	default:
		return query
	}
}
