package repository

import (
	"time"

	"gorm.io/gorm"

	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

type userOverviewFamilyRow struct {
	ID        string
	Archived  bool
	CreatedBy string
}

// GetUserOverview aggregates statistics for the user across every family they
// actively belong to. Archived families are included in family counts but
// excluded from task, todo, and group totals.
func (r *FamilyRepo) GetUserOverview(userID string, now time.Time) (*types.UserOverview, error) {
	overview := &types.UserOverview{}

	var families []userOverviewFamilyRow
	if err := r.db.Table("families").
		Select("families.id, families.archived, families.created_by").
		Joins("JOIN family_members ON family_members.family_id = families.id").
		Where("family_members.user_id = ? AND family_members.status = ?", userID, string(types.MemberStatusActive)).
		Scan(&families).Error; err != nil {
		return nil, err
	}

	activeFamilyIDs := make([]string, 0, len(families))
	overview.Families.Total = int64(len(families))
	for _, family := range families {
		if family.CreatedBy == userID {
			overview.Families.Owned++
		}
		if family.Archived {
			overview.Families.Archived++
			continue
		}
		overview.Families.Active++
		activeFamilyIDs = append(activeFamilyIDs, family.ID)
	}

	if len(activeFamilyIDs) == 0 {
		return overview, nil
	}

	var taskStats struct {
		Total    int64
		Enabled  int64
		Archived int64
	}
	if err := r.db.Table("tasks").
		Select("COUNT(*) AS total, COALESCE(SUM(CASE WHEN enabled = ? AND archived = ? THEN 1 ELSE 0 END), 0) AS enabled, COALESCE(SUM(CASE WHEN archived = ? THEN 1 ELSE 0 END), 0) AS archived", true, false, true).
		Where("family_id IN ? AND is_root = ?", activeFamilyIDs, true).
		Scan(&taskStats).Error; err != nil {
		return nil, err
	}
	overview.Tasks.Total = taskStats.Total
	overview.Tasks.Enabled = taskStats.Enabled
	overview.Tasks.Archived = taskStats.Archived

	if err := r.db.Table("family_groups").
		Where("family_id IN ?", activeFamilyIDs).
		Count(&overview.Groups.Total).Error; err != nil {
		return nil, err
	}
	if err := r.db.Table("family_group_members").
		Joins("JOIN family_groups ON family_groups.id = family_group_members.group_id").
		Where("family_group_members.user_id = ? AND family_group_members.status = ? AND family_groups.family_id IN ?", userID, string(types.MemberStatusActive), activeFamilyIDs).
		Distinct("family_group_members.group_id").
		Count(&overview.Groups.Joined).Error; err != nil {
		return nil, err
	}

	visiblePendingTodos := func() *gorm.DB {
		return r.db.Table("todos").
			Where("todos.family_id IN ? AND todos.status = ?", activeFamilyIDs, string(types.TodoStatusPending)).
			Where("(todos.group_id IS NULL OR todos.group_id = '' OR EXISTS (SELECT 1 FROM family_group_members fgm WHERE fgm.group_id = todos.group_id AND fgm.user_id = ? AND fgm.status = ?))", userID, string(types.MemberStatusActive))
	}
	if err := visiblePendingTodos().Count(&overview.Todos.Pending).Error; err != nil {
		return nil, err
	}
	if err := visiblePendingTodos().
		Where("todos.due_date < ?", now).
		Count(&overview.Todos.Overdue).Error; err != nil {
		return nil, err
	}

	return overview, nil
}
