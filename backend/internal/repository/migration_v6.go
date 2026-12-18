package repository

import (
	"fmt"

	"gorm.io/gorm"
)

// legacyNotificationPolicyModel mirrors the v6 policy table. Policies were
// deferred when notifications became user-scoped; v7 drops this table.
type legacyNotificationPolicyModel struct {
	BaseModel
	FamilyID       string `gorm:"uniqueIndex:idx_notification_policy_scope,priority:1;index;type:char(36);not null"`
	ScopeType      string `gorm:"uniqueIndex:idx_notification_policy_scope,priority:2;size:16;not null;default:family"`
	ScopeID        string `gorm:"uniqueIndex:idx_notification_policy_scope,priority:3;type:char(36);not null;default:''"`
	Event          string `gorm:"uniqueIndex:idx_notification_policy_scope,priority:4;size:64;not null"`
	Enabled        bool   `gorm:"not null;default:false"`
	ChannelIDs     string `gorm:"type:text"`
	Audience       string `gorm:"type:text"`
	LookaheadHours int    `gorm:"not null;default:24"`
	IncludeOverdue bool   `gorm:"not null;default:true"`
	SendTimes      string `gorm:"type:text"`
	QuietHours     string `gorm:"type:text"`
	SortOrder      int    `gorm:"not null;default:0"`
}

func (legacyNotificationPolicyModel) TableName() string { return "notification_policies" }

// migrateV6NotificationPolicies adds the legacy scope-aware notification
// policy table.
func migrateV6NotificationPolicies(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&legacyNotificationPolicyModel{}); err != nil {
		return fmt.Errorf("ensure notification_policies table: %w", err)
	}
	return nil
}
