package repository

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
	"gorm.io/gorm"
)

const defaultFamilyTimezone = "Asia/Shanghai"

// migrationV2Checksum protects the already-applied v2 data migration against
// accidental edits. Update this only together with a new migration version.
const migrationV2Checksum = "35f03bd89f714c862a5938d03cab3b9d6a17f19fb8efe99344735467b906775e"

// migrateV2TaskTimezone converts pre-timezone data to the new model:
//   - every family gets a concrete IANA timezone (empty -> Asia/Shanghai);
//   - every task gets a concrete IANA timezone (empty -> family timezone);
//   - legacy schedule_data stored UTC clock time is converted to wall-clock
//     time in the task's timezone, using the task's local creation date as
//     the reference date for recurring schedules;
//   - once tasks keep their UTC instant in scheduled_at while date/time become
//     wall-clock values in the task timezone;
//   - interval tasks get an explicit start_date (local creation date).
func migrateV2TaskTimezone(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&TaskModel{}); err != nil {
		return fmt.Errorf("ensure tasks timezone columns: %w", err)
	}

	// Backfill family timezone first so tasks can inherit it.
	var families []FamilyModel
	if err := tx.Find(&families).Error; err != nil {
		return fmt.Errorf("load families: %w", err)
	}
	familyTZ := make(map[string]string, len(families))
	for _, f := range families {
		tz := f.Timezone
		if tz == "" || timeutil.ValidateTimezone(tz) != nil {
			tz = defaultFamilyTimezone
			if err := tx.Model(&FamilyModel{}).Where("id = ?", f.ID).UpdateColumn("timezone", tz).Error; err != nil {
				return fmt.Errorf("backfill family %s timezone: %w", f.ID, err)
			}
		}
		familyTZ[f.ID] = tz
	}

	var tasks []TaskModel
	if err := tx.Find(&tasks).Error; err != nil {
		return fmt.Errorf("load tasks: %w", err)
	}
	for i := range tasks {
		task := &tasks[i]
		tz := task.Timezone
		if tz == "" {
			tz = familyTZ[task.FamilyID]
		}
		if tz == "" {
			tz = defaultFamilyTimezone
		}
		if err := timeutil.ValidateTimezone(tz); err != nil {
			tz = defaultFamilyTimezone
		}
		loc := timeutil.LoadLocation(tz)

		ref := task.CreatedAt
		if ref.IsZero() {
			ref = timeutil.Now()
		}
		refLocal := ref.In(loc)

		updates := map[string]any{"timezone": tz}
		var sched map[string]any
		if err := json.Unmarshal([]byte(task.ScheduleData), &sched); err == nil && sched != nil {
			if task.ScheduleType == "once" {
				dateStr, _ := sched["date"].(string)
				timeStr, _ := sched["time"].(string)
				if dateStr != "" {
					if timeStr == "" {
						timeStr = "09:00"
					}
					if parsed, err := time.Parse("2006-01-02 15:04", dateStr+" "+timeStr); err == nil {
						instantUTC := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), parsed.Hour(), parsed.Minute(), 0, 0, time.UTC)
						local := instantUTC.In(loc)
						sched["date"] = local.Format("2006-01-02")
						sched["time"] = local.Format("15:04")
						updates["scheduled_at"] = instantUTC
					}
				}
			} else {
				if timeStr, ok := sched["time"].(string); ok && timeStr != "" {
					if parsed, err := time.Parse("15:04", timeStr); err == nil {
						instantUTC := time.Date(refLocal.Year(), refLocal.Month(), refLocal.Day(), parsed.Hour(), parsed.Minute(), 0, 0, time.UTC)
						local := instantUTC.In(loc)
						sched["time"] = local.Format("15:04")
					}
				}
				updates["scheduled_at"] = nil
				if task.ScheduleType == "interval" {
					if startDate, _ := sched["start_date"].(string); startDate == "" {
						sched["start_date"] = refLocal.Format("2006-01-02")
					}
				}
			}
			if data, err := json.Marshal(sched); err == nil {
				updates["schedule_data"] = string(data)
			}
		}
		if err := tx.Model(&TaskModel{}).Where("id = ?", task.ID).UpdateColumns(updates).Error; err != nil {
			return fmt.Errorf("backfill task %s: %w", task.ID, err)
		}
	}
	return nil
}
