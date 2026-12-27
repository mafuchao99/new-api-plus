package model

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	routeLineAccessQueryChunkSize = 500
	routeLineAccessInsertBatch    = 200
)

type RouteLineUserAccess struct {
	Id          int       `json:"id"`
	RouteLineId int       `json:"route_line_id" gorm:"not null;uniqueIndex:idx_route_line_user_access"`
	UserId      int       `json:"user_id" gorm:"index;not null;uniqueIndex:idx_route_line_user_access"`
	AccessType  string    `json:"access_type" gorm:"type:varchar(16);not null"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (RouteLineUserAccess) TableName() string {
	return "route_line_user_accesses"
}

type RouteLineAccessActor struct {
	UserId  int
	IsAdmin bool
}

type RouteLineAccessSnapshot struct {
	AccessMode string
	AccessType string
}

type RouteLineAccessCounts struct {
	AllowCount int
	DenyCount  int
}

type RouteLineAccessUserItem struct {
	Id          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Role        int    `json:"role"`
	Status      int    `json:"status"`
	Group       string `json:"group"`
}

type UserRouteAccessProfile struct {
	AllowedRouteLineIds []int
	DeniedRouteLineIds  []int
}

func RouteLineUserAccessTypeForMode(mode string) string {
	if NormalizeRouteLineAccessMode(mode) == RouteLineAccessModeExclusive {
		return RouteLineUserAccessAllow
	}
	return RouteLineUserAccessDeny
}

// IsActorAuthorizedForRouteLine checks whether an actor is authorized to use a
// route line based on its access_mode (public/exclusive) and allow/deny rules.
// Admins are always authorized. It intentionally does not check Enabled/Visible.
func IsActorAuthorizedForRouteLine(actor RouteLineAccessActor, line RouteLine, accessByLine map[int]string) bool {
	if actor.IsAdmin {
		return true
	}
	accessType := ""
	if accessByLine != nil {
		accessType = accessByLine[line.Id]
	}
	if line.EffectiveAccessMode() == RouteLineAccessModeExclusive {
		return actor.UserId > 0 && accessType == RouteLineUserAccessAllow
	}
	if actor.UserId > 0 && accessType == RouteLineUserAccessDeny {
		return false
	}
	return true
}

// IsActorAuthorizedForSnapshot evaluates authorization using an atomic
// (access_mode, access_type) pair fetched in a single SQL statement.
func IsActorAuthorizedForSnapshot(actor RouteLineAccessActor, snapshot RouteLineAccessSnapshot) bool {
	if actor.IsAdmin {
		return true
	}
	if NormalizeRouteLineAccessMode(snapshot.AccessMode) == RouteLineAccessModeExclusive {
		return actor.UserId > 0 && snapshot.AccessType == RouteLineUserAccessAllow
	}
	if actor.UserId > 0 && snapshot.AccessType == RouteLineUserAccessDeny {
		return false
	}
	return true
}

func CanActorUseRouteLine(actor RouteLineAccessActor, line RouteLine, accessByLine map[int]string) bool {
	if !line.Enabled {
		return false
	}
	return IsActorAuthorizedForRouteLine(actor, line, accessByLine)
}

func CanActorSeeRouteLine(actor RouteLineAccessActor, line RouteLine, accessByLine map[int]string) bool {
	if !line.Enabled || !line.Visible {
		return false
	}
	if line.Slot != nil && !line.Slot.Enabled {
		return false
	}
	return IsActorAuthorizedForRouteLine(actor, line, accessByLine)
}

func CanActorSeeRouteLineWithSnapshot(actor RouteLineAccessActor, line RouteLine, snapshots map[int]RouteLineAccessSnapshot) bool {
	if !line.Enabled || !line.Visible {
		return false
	}
	if line.Slot != nil && !line.Slot.Enabled {
		return false
	}
	if snapshots != nil {
		if snap, ok := snapshots[line.Id]; ok {
			return IsActorAuthorizedForSnapshot(actor, snap)
		}
	}
	return IsActorAuthorizedForRouteLine(actor, line, nil)
}

// GetUserRouteLineAccessSnapshots reads route_lines.access_mode together with
// route_line_user_accesses.access_type in a single SQL LEFT JOIN statement so
// both fields come from the same MVCC snapshot.
func GetUserRouteLineAccessSnapshots(userId int, lineIds []int) (map[int]RouteLineAccessSnapshot, error) {
	result := make(map[int]RouteLineAccessSnapshot)
	type snapRow struct {
		RouteLineId int
		AccessMode  string
		AccessType  string
	}
	runQuery := func(filterIds []int) error {
		query := DB.
			Table("route_lines").
			Select("route_lines.id AS route_line_id, route_lines.access_mode AS access_mode, COALESCE(ua.access_type, '') AS access_type").
			Joins("LEFT JOIN route_line_user_accesses AS ua ON ua.route_line_id = route_lines.id AND ua.user_id = ?", userId)
		if len(filterIds) > 0 {
			query = query.Where("route_lines.id IN ?", filterIds)
		}
		rows := make([]snapRow, 0)
		if err := query.Scan(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			result[row.RouteLineId] = RouteLineAccessSnapshot{
				AccessMode: NormalizeRouteLineAccessMode(row.AccessMode),
				AccessType: row.AccessType,
			}
		}
		return nil
	}

	if lineIds == nil {
		if err := runQuery(nil); err != nil {
			return nil, err
		}
		return result, nil
	}
	cleanIds := uniquePositiveInts(lineIds)
	if len(cleanIds) == 0 {
		return result, nil
	}
	for start := 0; start < len(cleanIds); start += routeLineAccessQueryChunkSize {
		end := min(start+routeLineAccessQueryChunkSize, len(cleanIds))
		if err := runQuery(cleanIds[start:end]); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func GetUserRouteLineAccessMap(userId int) (map[int]string, error) {
	result := make(map[int]string)
	if userId <= 0 {
		return result, nil
	}
	rows := make([]RouteLineUserAccess, 0)
	if err := DB.
		Select("route_line_id", "access_type").
		Where("user_id = ?", userId).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.RouteLineId] = row.AccessType
	}
	return result, nil
}

func ListUserRouteLineAccessMaps(userIds []int) (map[int]map[int]string, error) {
	return listUserRouteLineAccessMapsTx(DB, userIds)
}

func listUserRouteLineAccessMapsTx(tx *gorm.DB, userIds []int) (map[int]map[int]string, error) {
	result := make(map[int]map[int]string)
	cleanIds := uniquePositiveInts(userIds)
	if len(cleanIds) == 0 {
		return result, nil
	}
	for start := 0; start < len(cleanIds); start += routeLineAccessQueryChunkSize {
		end := min(start+routeLineAccessQueryChunkSize, len(cleanIds))
		rows := make([]RouteLineUserAccess, 0)
		if err := tx.
			Select("user_id", "route_line_id", "access_type").
			Where("user_id IN ?", cleanIds[start:end]).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			if result[row.UserId] == nil {
				result[row.UserId] = make(map[int]string)
			}
			result[row.UserId][row.RouteLineId] = row.AccessType
		}
	}
	return result, nil
}

func GetUserAdminMap(userIds []int) (map[int]bool, error) {
	return getUserAdminMapTx(DB, userIds)
}

func getUserAdminMapTx(tx *gorm.DB, userIds []int) (map[int]bool, error) {
	result := make(map[int]bool)
	cleanIds := uniquePositiveInts(userIds)
	if len(cleanIds) == 0 {
		return result, nil
	}
	for start := 0; start < len(cleanIds); start += routeLineAccessQueryChunkSize {
		end := min(start+routeLineAccessQueryChunkSize, len(cleanIds))
		var users []User
		if err := tx.
			Select("id", "role").
			Where("id IN ?", cleanIds[start:end]).
			Find(&users).Error; err != nil {
			return nil, err
		}
		for _, user := range users {
			result[user.Id] = user.Role >= common.RoleAdminUser
		}
	}
	return result, nil
}

func CountRouteLineUserAccessByLineIds(lineIds []int) (map[int]RouteLineAccessCounts, error) {
	counts := make(map[int]RouteLineAccessCounts)
	cleanIds := uniquePositiveInts(lineIds)
	if len(cleanIds) == 0 {
		return counts, nil
	}
	type countRow struct {
		RouteLineId int
		AccessType  string
		Cnt         int
	}
	for start := 0; start < len(cleanIds); start += routeLineAccessQueryChunkSize {
		end := min(start+routeLineAccessQueryChunkSize, len(cleanIds))
		rows := make([]countRow, 0)
		if err := DB.
			Table("route_line_user_accesses").
			Select("route_line_user_accesses.route_line_id, route_line_user_accesses.access_type, COUNT(*) AS cnt").
			Joins("INNER JOIN users ON users.id = route_line_user_accesses.user_id AND users.deleted_at IS NULL").
			Where("route_line_user_accesses.route_line_id IN ?", cleanIds[start:end]).
			Where("NOT (route_line_user_accesses.access_type = ? AND users.role >= ?)", RouteLineUserAccessDeny, common.RoleAdminUser).
			Group("route_line_user_accesses.route_line_id, route_line_user_accesses.access_type").
			Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			item := counts[row.RouteLineId]
			switch row.AccessType {
			case RouteLineUserAccessAllow:
				item.AllowCount = row.Cnt
			case RouteLineUserAccessDeny:
				item.DenyCount = row.Cnt
			}
			counts[row.RouteLineId] = item
		}
	}
	return counts, nil
}

func ListRouteLineAccessUsers(routeLineId int, accessType string) ([]RouteLineAccessUserItem, error) {
	if routeLineId <= 0 {
		return []RouteLineAccessUserItem{}, nil
	}
	rows := make([]RouteLineUserAccess, 0)
	if err := DB.
		Select("user_id").
		Where("route_line_id = ? AND access_type = ?", routeLineId, accessType).
		Order("user_id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []RouteLineAccessUserItem{}, nil
	}

	userIds := make([]int, 0, len(rows))
	for _, row := range rows {
		userIds = append(userIds, row.UserId)
	}
	items := make([]RouteLineAccessUserItem, 0, len(userIds))
	for start := 0; start < len(userIds); start += routeLineAccessQueryChunkSize {
		end := min(start+routeLineAccessQueryChunkSize, len(userIds))
		var users []User
		query := DB.
			Select([]string{"id", "username", "display_name", "role", "status", commonGroupCol}).
			Where("id IN ?", userIds[start:end])
		if accessType == RouteLineUserAccessDeny {
			query = query.Where("role < ?", common.RoleAdminUser)
		}
		if err := query.Order("id ASC").Find(&users).Error; err != nil {
			return nil, err
		}
		for _, user := range users {
			items = append(items, RouteLineAccessUserItem{
				Id:          user.Id,
				Username:    user.Username,
				DisplayName: user.DisplayName,
				Role:        user.Role,
				Status:      user.Status,
				Group:       user.Group,
			})
		}
	}
	return items, nil
}

// SaveRouteLineUserAccess replaces access rules for one route line.
// Locking order across all ACL writers is strictly: RouteLine (id ASC) -> User (id ASC).
func SaveRouteLineUserAccess(routeLineId int, accessMode *string, userIds []int) (string, error) {
	if routeLineId <= 0 {
		return "", errors.New("invalid route line id")
	}
	cleanUserIds, err := validatePositiveUniqueInts(userIds, "user_ids")
	if err != nil {
		return "", err
	}

	var effectiveMode string
	err = DB.Transaction(func(tx *gorm.DB) error {
		var line RouteLine
		if err := lockForUpdate(tx).First(&line, "id = ?", routeLineId).Error; err != nil {
			return err
		}
		effectiveMode = line.EffectiveAccessMode()
		if accessMode != nil {
			effectiveMode = NormalizeRouteLineAccessMode(*accessMode)
			if line.AccessMode != effectiveMode {
				if err := tx.Model(&RouteLine{}).Where("id = ?", line.Id).Update("access_mode", effectiveMode).Error; err != nil {
					return err
				}
			}
		}

		existingRows := make([]RouteLineUserAccess, 0)
		if err := tx.Where("route_line_id = ?", routeLineId).Find(&existingRows).Error; err != nil {
			return err
		}

		lockUserIds := make([]int, 0, len(cleanUserIds)+len(existingRows))
		lockUserIds = append(lockUserIds, cleanUserIds...)
		for _, row := range existingRows {
			lockUserIds = append(lockUserIds, row.UserId)
		}
		lockUserIds = uniquePositiveInts(lockUserIds)

		accessType := RouteLineUserAccessTypeForMode(effectiveMode)
		userRoleById := make(map[int]int, len(lockUserIds))
		for start := 0; start < len(lockUserIds); start += routeLineAccessQueryChunkSize {
			end := min(start+routeLineAccessQueryChunkSize, len(lockUserIds))
			var users []User
			if err := lockForUpdate(tx).
				Select("id", "role").
				Where("id IN ?", lockUserIds[start:end]).
				Order("id ASC").
				Find(&users).Error; err != nil {
				return err
			}
			for _, user := range users {
				userRoleById[user.Id] = user.Role
			}
		}
		for _, uid := range cleanUserIds {
			role, ok := userRoleById[uid]
			if !ok {
				return fmt.Errorf("user #%d does not exist", uid)
			}
			if accessType == RouteLineUserAccessDeny && role >= common.RoleAdminUser {
				return errors.New("admin users cannot be hidden from route lines")
			}
		}

		desiredSet := make(map[int]struct{}, len(cleanUserIds))
		for _, uid := range cleanUserIds {
			desiredSet[uid] = struct{}{}
		}
		existingMatching := make(map[int]struct{}, len(existingRows))
		deleteIds := make([]int, 0)
		for _, row := range existingRows {
			_, wanted := desiredSet[row.UserId]
			if wanted && row.AccessType == accessType {
				existingMatching[row.UserId] = struct{}{}
			} else {
				deleteIds = append(deleteIds, row.Id)
			}
		}
		for start := 0; start < len(deleteIds); start += routeLineAccessQueryChunkSize {
			end := min(start+routeLineAccessQueryChunkSize, len(deleteIds))
			if err := tx.Where("id IN ?", deleteIds[start:end]).Delete(&RouteLineUserAccess{}).Error; err != nil {
				return err
			}
		}

		toInsert := make([]RouteLineUserAccess, 0, len(cleanUserIds))
		for _, uid := range cleanUserIds {
			if _, ok := existingMatching[uid]; ok {
				continue
			}
			toInsert = append(toInsert, RouteLineUserAccess{
				RouteLineId: routeLineId,
				UserId:      uid,
				AccessType:  accessType,
			})
		}
		if len(toInsert) == 0 {
			return nil
		}
		return tx.CreateInBatches(&toInsert, routeLineAccessInsertBatch).Error
	})
	if err != nil {
		return "", err
	}
	return effectiveMode, nil
}

func GetUserRouteAccessProfile(userId int) (*UserRouteAccessProfile, error) {
	profile := &UserRouteAccessProfile{
		AllowedRouteLineIds: make([]int, 0),
		DeniedRouteLineIds:  make([]int, 0),
	}
	if userId <= 0 {
		return profile, nil
	}

	type rowItem struct {
		RouteLineId int
		AccessMode  string
		AccessType  string
	}
	rows := make([]rowItem, 0)
	if err := DB.
		Table("route_line_user_accesses").
		Select("route_line_user_accesses.route_line_id, route_lines.access_mode, route_line_user_accesses.access_type").
		Joins("INNER JOIN route_lines ON route_lines.id = route_line_user_accesses.route_line_id").
		Where("route_line_user_accesses.user_id = ?", userId).
		Order("route_line_user_accesses.route_line_id ASC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		mode := NormalizeRouteLineAccessMode(row.AccessMode)
		if mode == RouteLineAccessModeExclusive && row.AccessType == RouteLineUserAccessAllow {
			profile.AllowedRouteLineIds = append(profile.AllowedRouteLineIds, row.RouteLineId)
		} else if mode == RouteLineAccessModePublic && row.AccessType == RouteLineUserAccessDeny {
			profile.DeniedRouteLineIds = append(profile.DeniedRouteLineIds, row.RouteLineId)
		}
	}
	return profile, nil
}

// SaveUserRouteAccess replaces access rules for one user.
// Locking order across all ACL writers is strictly: RouteLine (id ASC) -> User (id ASC).
func SaveUserRouteAccess(userId int, allowedLineIds []int, deniedLineIds []int) error {
	if userId <= 0 {
		return errors.New("invalid user id")
	}
	cleanAllowed, err := validatePositiveUniqueInts(allowedLineIds, "allowed_route_line_ids")
	if err != nil {
		return err
	}
	cleanDenied, err := validatePositiveUniqueInts(deniedLineIds, "denied_route_line_ids")
	if err != nil {
		return err
	}

	allowedSet := make(map[int]struct{}, len(cleanAllowed))
	for _, id := range cleanAllowed {
		allowedSet[id] = struct{}{}
	}
	for _, id := range cleanDenied {
		if _, conflict := allowedSet[id]; conflict {
			return errors.New("a route line cannot be both allowed and denied for the same user")
		}
	}

	return DB.Transaction(func(tx *gorm.DB) error {
		existingRows := make([]RouteLineUserAccess, 0)
		if err := tx.Where("user_id = ?", userId).Find(&existingRows).Error; err != nil {
			return err
		}

		lockLineIds := make([]int, 0, len(cleanAllowed)+len(cleanDenied)+len(existingRows))
		lockLineIds = append(lockLineIds, cleanAllowed...)
		lockLineIds = append(lockLineIds, cleanDenied...)
		for _, row := range existingRows {
			lockLineIds = append(lockLineIds, row.RouteLineId)
		}
		lockLineIds = uniquePositiveInts(lockLineIds)

		// Lock RouteLines first (id ASC), then User, to match SaveRouteLineUserAccess order.
		modeByLineId := make(map[int]string, len(lockLineIds))
		for start := 0; start < len(lockLineIds); start += routeLineAccessQueryChunkSize {
			end := min(start+routeLineAccessQueryChunkSize, len(lockLineIds))
			lines := make([]RouteLine, 0, end-start)
			if err := lockForUpdate(tx).
				Select("id", "access_mode").
				Where("id IN ?", lockLineIds[start:end]).
				Order("id ASC").
				Find(&lines).Error; err != nil {
				return err
			}
			for _, line := range lines {
				modeByLineId[line.Id] = line.EffectiveAccessMode()
			}
		}

		var user User
		if err := lockForUpdate(tx).Select("id", "role").First(&user, "id = ?", userId).Error; err != nil {
			return err
		}
		if user.Role >= common.RoleAdminUser && len(cleanDenied) > 0 {
			return errors.New("admin users cannot be hidden from route lines")
		}

		// Re-read existing rows after locking RouteLine + User to observe committed state.
		existingRows = existingRows[:0]
		if err := tx.Where("user_id = ?", userId).Find(&existingRows).Error; err != nil {
			return err
		}

		for _, id := range cleanAllowed {
			mode, ok := modeByLineId[id]
			if !ok {
				return fmt.Errorf("route line #%d does not exist", id)
			}
			if mode != RouteLineAccessModeExclusive {
				return fmt.Errorf("route line #%d is not an exclusive route line", id)
			}
		}
		for _, id := range cleanDenied {
			mode, ok := modeByLineId[id]
			if !ok {
				return fmt.Errorf("route line #%d does not exist", id)
			}
			if mode != RouteLineAccessModePublic {
				return fmt.Errorf("route line #%d is not a public route line", id)
			}
		}

		desiredTypeByLine := make(map[int]string, len(cleanAllowed)+len(cleanDenied))
		for _, id := range cleanAllowed {
			desiredTypeByLine[id] = RouteLineUserAccessAllow
		}
		for _, id := range cleanDenied {
			desiredTypeByLine[id] = RouteLineUserAccessDeny
		}

		existingMatching := make(map[int]struct{}, len(existingRows))
		deleteIds := make([]int, 0)
		for _, row := range existingRows {
			if wantedType, ok := desiredTypeByLine[row.RouteLineId]; ok && row.AccessType == wantedType {
				existingMatching[row.RouteLineId] = struct{}{}
			} else {
				deleteIds = append(deleteIds, row.Id)
			}
		}
		for start := 0; start < len(deleteIds); start += routeLineAccessQueryChunkSize {
			end := min(start+routeLineAccessQueryChunkSize, len(deleteIds))
			if err := tx.Where("id IN ?", deleteIds[start:end]).Delete(&RouteLineUserAccess{}).Error; err != nil {
				return err
			}
		}

		toInsert := make([]RouteLineUserAccess, 0, len(desiredTypeByLine))
		for _, id := range cleanAllowed {
			if _, ok := existingMatching[id]; ok {
				continue
			}
			toInsert = append(toInsert, RouteLineUserAccess{
				RouteLineId: id,
				UserId:      userId,
				AccessType:  RouteLineUserAccessAllow,
			})
		}
		for _, id := range cleanDenied {
			if _, ok := existingMatching[id]; ok {
				continue
			}
			toInsert = append(toInsert, RouteLineUserAccess{
				RouteLineId: id,
				UserId:      userId,
				AccessType:  RouteLineUserAccessDeny,
			})
		}
		if len(toInsert) == 0 {
			return nil
		}
		return tx.CreateInBatches(&toInsert, routeLineAccessInsertBatch).Error
	})
}

func validatePositiveUniqueInts(ids []int, field string) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	seen := make(map[int]struct{}, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, fmt.Errorf("%s contains invalid id %d", field, id)
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	sort.Ints(out)
	return out, nil
}

func uniquePositiveInts(ids []int) []int {
	if len(ids) == 0 {
		return []int{}
	}
	seen := make(map[int]struct{}, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}
