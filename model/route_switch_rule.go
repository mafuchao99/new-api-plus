package model

import (
	"context"
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	RouteSwitchNonStream = "non_stream"
	RouteSwitchStream    = "stream"
	RouteSwitchAll       = "all"
	RouteSwitchObserve   = "observe"
	RouteSwitchAuto      = "auto"

	RouteSwitchActive         = "active"
	RouteSwitchObserved       = "observed"
	RouteSwitchAutoRestored   = "auto_restored"
	RouteSwitchManualRestored = "manual_restored"
	RouteSwitchSkipped        = "skipped"

	// Zero already marks an inactive override. Keep permanent overrides distinct
	// from restored rows, while exposing zero as the record's lack of a deadline.
	routeSwitchPermanentExpiry = -1
)

type RouteSwitchRuleConfig struct {
	Name           string `json:"name" gorm:"size:128;not null"`
	ChannelId      int    `json:"channel_id" gorm:"index;not null"`
	SourceLineId   int    `json:"source_line_id"`
	RequestType    string `json:"request_type" gorm:"size:16;not null"`
	WindowSeconds  int    `json:"window_seconds"`
	Threshold      int    `json:"threshold"`
	RouteSlotId    int    `json:"route_slot_id"`
	TargetLineId   int    `json:"target_line_id"`
	Mode           string `json:"mode" gorm:"size:16;not null"`
	RestoreMinutes int    `json:"restore_minutes"`
	LockOnSwitch   bool   `json:"lock_on_switch"`
	Enabled        bool   `json:"enabled"`
}

type RouteSwitchRule struct {
	Id int `json:"id"`
	RouteSwitchRuleConfig
	Revision  int64          `json:"-"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`
}

type RouteSwitchRuleView struct {
	RouteSwitchRule
	ChannelName    string `json:"channel_name"`
	SourceLineName string `json:"source_line_name"`
	SlotName       string `json:"slot_name"`
	TargetLineName string `json:"target_line_name"`
	Hits24h        int    `json:"hits_24h"`
	LastHitAt      int64  `json:"last_hit_at"`
	ActiveCount    int    `json:"active_count"`
}

type RouteSwitchRecord struct {
	Id            int    `json:"id"`
	RuleId        int    `json:"rule_id" gorm:"index"`
	RuleName      string `json:"rule_name" gorm:"size:128"`
	TokenId       int    `json:"token_id" gorm:"index"`
	TokenName     string `json:"token_name" gorm:"type:text"`
	ChannelName   string `json:"channel_name" gorm:"type:text"`
	SlotName      string `json:"slot_name" gorm:"type:text"`
	FromLineName  string `json:"from_line_name" gorm:"type:text"`
	ToLineName    string `json:"to_line_name" gorm:"type:text"`
	ObservedCount int    `json:"observed_count"`
	Threshold     int    `json:"threshold"`
	WindowSeconds int    `json:"window_seconds"`
	RequestType   string `json:"request_type" gorm:"size:16"`
	Mode          string `json:"mode" gorm:"size:16"`
	LockOnSwitch  bool   `json:"lock_on_switch"`
	Status        string `json:"status" gorm:"size:20;index:idx_route_switch_records_status_expiry"`
	CreatedAt     int64  `json:"created_at" gorm:"index"`
	ExpiresAt     int64  `json:"expires_at" gorm:"index:idx_route_switch_records_status_expiry"`
	RestoredAt    int64  `json:"restored_at"`
	Reason        string `json:"reason" gorm:"size:32"`
	RequestId     string `json:"request_id" gorm:"size:64"`
}

// RouteSwitchOverride keeps one override per token and slot. History is stored
// separately so restoring a token never rewrites its manual route preference.
type RouteSwitchOverride struct {
	Id           int
	TokenId      int `gorm:"uniqueIndex:idx_route_switch_override_token_slot"`
	RouteSlotId  int `gorm:"uniqueIndex:idx_route_switch_override_token_slot"`
	TargetLineId int
	ChannelId    int
	RecordId     int `gorm:"index"`
	ExpiresAt    int64
	LockOnSwitch bool
}

type RouteSwitchOption struct {
	Id   int    `json:"id"`
	Name string `json:"name"`
}

type RouteSwitchLineOption struct {
	RouteSwitchOption
	SlotId int `json:"slot_id"`
}

type RouteSwitchOptions struct {
	Channels []RouteSwitchOption     `json:"channels"`
	Slots    []RouteSwitchOption     `json:"slots"`
	Lines    []RouteSwitchLineOption `json:"lines"`
}

func GetRouteSwitchOptions(ctx context.Context) (RouteSwitchOptions, error) {
	options := RouteSwitchOptions{
		Channels: []RouteSwitchOption{},
		Slots:    []RouteSwitchOption{},
		Lines:    []RouteSwitchLineOption{},
	}
	db := DB.WithContext(ctx)
	if err := db.Model(&Channel{}).Select("id", "name").
		Where("status = ?", common.ChannelStatusEnabled).Order("name, id").Scan(&options.Channels).Error; err != nil {
		return options, err
	}
	if err := db.Model(&RouteSlot{}).Select("id", "name").
		Where("enabled = ?", true).Order("sort, id").Scan(&options.Slots).Error; err != nil {
		return options, err
	}
	err := db.Model(&RouteLine{}).
		Select("route_lines.id, route_lines.name, route_lines.slot_id").
		Joins("JOIN route_slots ON route_slots.id = route_lines.slot_id").
		Where("route_lines.enabled = ? AND route_slots.enabled = ?", true, true).
		Order("route_lines.sort, route_lines.id").Scan(&options.Lines).Error
	return options, err
}

func GetRouteSwitchTarget(ctx context.Context, id int) (*RouteLine, error) {
	var line RouteLine
	err := DB.WithContext(ctx).Preload("Slot").
		Preload("ModelPrices", "enabled = ?", true).
		Preload("Bindings", func(db *gorm.DB) *gorm.DB {
			return db.Where("enabled = ?", true).Order("priority DESC, id")
		}).
		Preload("Bindings.Channel").Take(&line, "id = ?", id).Error
	return &line, err
}

func ListEnabledRouteSwitchRules(ctx context.Context) ([]RouteSwitchRule, error) {
	var rules []RouteSwitchRule
	err := DB.WithContext(ctx).Where("enabled = ?", true).Order("id").Find(&rules).Error
	return rules, err
}

func ListRouteSwitchRules(ctx context.Context, now int64) ([]RouteSwitchRuleView, int, error) {
	rules := make([]RouteSwitchRuleView, 0)
	db := DB.WithContext(ctx)
	err := db.Model(&RouteSwitchRule{}).
		Select("route_switch_rules.*, COALESCE(channels.name, '') AS channel_name, COALESCE(source_lines.name, '') AS source_line_name, COALESCE(route_slots.name, '') AS slot_name, COALESCE(route_lines.name, '') AS target_line_name").
		Joins("LEFT JOIN channels ON channels.id = route_switch_rules.channel_id").
		Joins("LEFT JOIN route_lines AS source_lines ON source_lines.id = route_switch_rules.source_line_id").
		Joins("LEFT JOIN route_slots ON route_slots.id = route_switch_rules.route_slot_id").
		Joins("LEFT JOIN route_lines ON route_lines.id = route_switch_rules.target_line_id").
		Order("route_switch_rules.id DESC").Scan(&rules).Error
	if err != nil {
		return nil, 0, err
	}
	var stats []struct {
		RuleId      int
		Hits24h     int
		LastHitAt   int64
		ActiveCount int
	}
	err = db.Model(&RouteSwitchRecord{}).
		Select("rule_id, SUM(CASE WHEN created_at > ? THEN 1 ELSE 0 END) AS hits24h, MAX(created_at) AS last_hit_at, SUM(CASE WHEN status = ? AND (expires_at = 0 OR expires_at > ?) THEN 1 ELSE 0 END) AS active_count", now-86400, RouteSwitchActive, now).
		Group("rule_id").Scan(&stats).Error
	if err != nil {
		return nil, 0, err
	}
	positions := make(map[int]int, len(rules))
	for index, rule := range rules {
		positions[rule.Id] = index
	}
	active := 0
	for _, stat := range stats {
		active += stat.ActiveCount
		if index, ok := positions[stat.RuleId]; ok {
			rules[index].Hits24h = stat.Hits24h
			rules[index].LastHitAt = stat.LastHitAt
			rules[index].ActiveCount = stat.ActiveCount
		}
	}
	return rules, active, nil
}

func GetRouteSwitchRule(ctx context.Context, id int) (RouteSwitchRule, error) {
	var rule RouteSwitchRule
	err := DB.WithContext(ctx).First(&rule, "id = ?", id).Error
	return rule, err
}

func SaveRouteSwitchRule(ctx context.Context, id int, config RouteSwitchRuleConfig) (int, error) {
	rule := RouteSwitchRule{Id: id, RouteSwitchRuleConfig: config, Revision: time.Now().UnixNano()}
	db := DB.WithContext(ctx)
	if id == 0 {
		err := db.Create(&rule).Error
		return rule.Id, err
	}
	result := db.Model(&RouteSwitchRule{}).Where("id = ?", id).
		Select("name", "channel_id", "source_line_id", "request_type", "window_seconds", "threshold", "route_slot_id", "target_line_id", "mode", "restore_minutes", "lock_on_switch", "enabled", "revision").
		Updates(&rule)
	if result.Error == nil && result.RowsAffected == 0 {
		return 0, gorm.ErrRecordNotFound
	}
	return id, result.Error
}

func SetRouteSwitchRuleEnabled(ctx context.Context, id int, enabled bool, revision int64) error {
	result := DB.WithContext(ctx).Model(&RouteSwitchRule{}).
		Where("id = ? AND revision = ?", id, revision).
		Updates(map[string]any{"enabled": enabled, "revision": time.Now().UnixNano()})
	if result.Error == nil && result.RowsAffected == 0 {
		return errors.New("route switch rule has changed, reload it and try again")
	}
	return result.Error
}

func DeleteRouteSwitchRule(ctx context.Context, id int) error {
	result := DB.WithContext(ctx).Delete(&RouteSwitchRule{}, "id = ?", id)
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

func ListRouteSwitchRecords(ctx context.Context, status string, start, size int, now int64) ([]RouteSwitchRecord, int64, error) {
	records := make([]RouteSwitchRecord, 0)
	query := DB.WithContext(ctx).Model(&RouteSwitchRecord{})
	switch status {
	case RouteSwitchActive:
		query = query.Where("status = ? AND (expires_at = 0 OR expires_at > ?)", RouteSwitchActive, now)
	case RouteSwitchAutoRestored:
		query = query.Where("status = ? AND expires_at > 0 AND expires_at <= ?", RouteSwitchActive, now)
	case RouteSwitchObserved, RouteSwitchManualRestored, RouteSwitchSkipped:
		query = query.Where("status = ?", status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Order("id DESC").Offset(start).Limit(size).Find(&records).Error; err != nil {
		return nil, 0, err
	}
	for i := range records {
		if records[i].Status == RouteSwitchActive && records[i].ExpiresAt > 0 && records[i].ExpiresAt <= now {
			records[i].Status = RouteSwitchAutoRestored
			records[i].RestoredAt = records[i].ExpiresAt
		}
	}
	return records, total, nil
}

func GetActiveRouteSwitchOverride(ctx context.Context, tokenId, slotId int, now int64) (*RouteSwitchOverride, error) {
	var override RouteSwitchOverride
	result := DB.WithContext(ctx).Model(&RouteSwitchOverride{}).Select("route_switch_overrides.*").
		Joins("JOIN tokens ON tokens.id = route_switch_overrides.token_id").
		Where("route_switch_overrides.token_id = ? AND route_switch_overrides.route_slot_id = ? AND (route_switch_overrides.expires_at = ? OR route_switch_overrides.expires_at > ?)", tokenId, slotId, routeSwitchPermanentExpiry, now).
		Where("COALESCE(tokens.route_locked, ?) = ?", false, false).
		Limit(1).Find(&override)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	return &override, nil
}

func activeRouteSwitchLocks(db *gorm.DB, tokenIds []int) ([]RouteSwitchOverride, error) {
	if len(tokenIds) == 0 {
		return nil, nil
	}
	var locks []RouteSwitchOverride
	err := db.Model(&RouteSwitchOverride{}).Select("route_switch_overrides.*").
		Joins("JOIN tokens ON tokens.id = route_switch_overrides.token_id").
		Where("route_switch_overrides.token_id IN ? AND route_switch_overrides.lock_on_switch = ? AND (route_switch_overrides.expires_at = ? OR route_switch_overrides.expires_at > ?)",
			tokenIds, true, routeSwitchPermanentExpiry, common.GetTimestamp()).
		Where("COALESCE(tokens.route_locked, ?) = ?", false, false).
		Find(&locks).Error
	return locks, err
}

func ListActiveRouteSwitchLocks(tokenIds []int) ([]RouteSwitchOverride, error) {
	return activeRouteSwitchLocks(DB, tokenIds)
}

// RecordRouteSwitchHit verifies the rule revision and reserves the token/slot
// before writing history. Both changes commit together.
func RecordRouteSwitchHit(ctx context.Context, rule RouteSwitchRule, record RouteSwitchRecord, now int64) error {
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var latest RouteSwitchRule
		err := lockForUpdate(tx).Select("id", "revision").
			Where("id = ? AND enabled = ?", rule.Id, true).Take(&latest).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && latest.Revision != rule.Revision) {
			return nil
		}
		if err != nil {
			return err
		}

		var token Token
		err = lockForUpdate(tx).Select("id", "name", "route_locked", "locked_route_slot_id", "locked_route_line_id").
			Take(&token, "id = ?", record.TokenId).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		record.TokenName = token.Name
		var slot RouteSlot
		err = tx.Select("id", "name", "default_route_line_id").Take(&slot, "id = ?", rule.RouteSlotId).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		record.SlotName = slot.Name
		var preference ApiKeyRouteOverride
		err = tx.Select("route_line_id").Where("token_id = ? AND route_slot_id = ?", token.Id, rule.RouteSlotId).
			Take(&preference).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		fromLineId := preference.RouteLineId
		if fromLineId == 0 && slot.DefaultRouteLineId != nil {
			fromLineId = *slot.DefaultRouteLineId
		}
		adminLocked := token.RouteLocked
		if adminLocked && token.LockedRouteSlotId != nil && *token.LockedRouteSlotId == rule.RouteSlotId && token.LockedRouteLineId != nil {
			fromLineId = *token.LockedRouteLineId
		}
		autoLocked := false
		if !adminLocked {
			var activeLock RouteSwitchOverride
			err = lockForUpdate(tx).Select("id", "target_line_id").
				Where("token_id = ? AND route_slot_id = ? AND lock_on_switch = ? AND (expires_at = ? OR expires_at > ?)",
					token.Id, rule.RouteSlotId, true, routeSwitchPermanentExpiry, now).
				Take(&activeLock).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if err == nil {
				autoLocked = true
				if activeLock.TargetLineId > 0 {
					fromLineId = activeLock.TargetLineId
				}
			}
		}
		locked := adminLocked || autoLocked
		if record.FromLineName == "" && fromLineId > 0 {
			var line RouteLine
			err := tx.Select("name").Take(&line, "id = ?", fromLineId).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			record.FromLineName = line.Name
		}
		switch {
		case locked:
			record.Status, record.Reason = RouteSwitchSkipped, "locked"
		case record.Status == RouteSwitchActive && fromLineId == rule.TargetLineId:
			record.Status, record.Reason = RouteSwitchSkipped, "already_target"
		}
		if record.Status != RouteSwitchActive {
			return tx.Create(&record).Error
		}
		record.LockOnSwitch = rule.LockOnSwitch

		override := RouteSwitchOverride{TokenId: token.Id, RouteSlotId: rule.RouteSlotId}
		err = tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "token_id"}, {Name: "route_slot_id"}}, DoNothing: true}).
			Create(&override).Error
		if err != nil {
			return err
		}
		expiresAt := int64(routeSwitchPermanentExpiry)
		if rule.RestoreMinutes > 0 {
			record.ExpiresAt = now + int64(rule.RestoreMinutes)*60
			expiresAt = record.ExpiresAt
		}
		reservation := tx.Model(&RouteSwitchOverride{}).
			Where("token_id = ? AND route_slot_id = ? AND expires_at <> ? AND expires_at <= ?", token.Id, rule.RouteSlotId, routeSwitchPermanentExpiry, now).
			Updates(map[string]any{
				"expires_at": expiresAt, "target_line_id": rule.TargetLineId, "channel_id": rule.ChannelId,
				"lock_on_switch": rule.LockOnSwitch,
			})
		if reservation.Error != nil || reservation.RowsAffected == 0 {
			return reservation.Error
		}
		if err := tx.Create(&record).Error; err != nil {
			return err
		}
		return tx.Model(&RouteSwitchOverride{}).Where("token_id = ? AND route_slot_id = ?", token.Id, rule.RouteSlotId).
			Update("record_id", record.Id).Error
	})
}

func RestoreRouteSwitch(ctx context.Context, recordId int, now int64) error {
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&RouteSwitchOverride{}).Where("record_id = ? AND (expires_at = ? OR expires_at > ?)", recordId, routeSwitchPermanentExpiry, now).
			Update("expires_at", 0)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("route switch override is no longer active")
		}
		result = tx.Model(&RouteSwitchRecord{}).Where("id = ? AND status = ?", recordId, RouteSwitchActive).
			Updates(map[string]any{"status": RouteSwitchManualRestored, "restored_at": now})
		if result.Error == nil && result.RowsAffected == 0 {
			return errors.New("route switch record was not found")
		}
		return result.Error
	})
}
