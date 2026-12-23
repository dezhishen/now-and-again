package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/logger"
	"github.com/dezhishen/now-and-again/backend/pkg/notification"
	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

const (
	defaultReminderScanPeriod = 5 * time.Minute
)

type pendingTodoLister interface {
	ListPendingTodosForNotification() ([]repository.TodoModel, error)
}

type notificationDeliveryStore interface {
	HasDelivery(dedupeKey string) (bool, error)
	RecordDelivery(userID, kind, dedupeKey string, deliveredAt time.Time) error
}

type notificationDeliverySender interface {
	notificationSender
	ResolveSetting(userID string) (*types.NotificationSetting, error)
	ResolveEventSetting(userID, event string) (*types.NotificationEventSetting, error)
}

type notificationUserLookup interface {
	FindUserByID(id string) (*repository.UserModel, error)
}

// NotificationReminderService scans pending todos and emits due-soon,
// overdue, and daily digest notifications. Successful deliveries are recorded
// by idempotency key so restarts and repeated scans do not duplicate messages.
type NotificationReminderService struct {
	todos      pendingTodoLister
	deliveries notificationDeliveryStore
	notifier   notificationDeliverySender
	users      notificationUserLookup
	now        func() time.Time
}

func NewNotificationReminderService(
	todos pendingTodoLister,
	deliveries notificationDeliveryStore,
	notifier notificationDeliverySender,
	users notificationUserLookup,
) *NotificationReminderService {
	return &NotificationReminderService{
		todos:      todos,
		deliveries: deliveries,
		notifier:   notifier,
		users:      users,
		now:        timeutil.Now,
	}
}

// Run performs an immediate scan and then scans periodically until ctx is done.
func (s *NotificationReminderService) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = defaultReminderScanPeriod
	}
	if err := s.RunOnce(ctx); err != nil {
		logger.Warnf("notification reminder scan failed: %v", err)
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.RunOnce(ctx); err != nil {
				logger.Warnf("notification reminder scan failed: %v", err)
			}
		}
	}
}

// RunOnce executes one deterministic reminder/digest scan.
func (s *NotificationReminderService) RunOnce(ctx context.Context) error {
	if s.todos == nil || s.deliveries == nil || s.notifier == nil {
		return nil
	}
	todos, err := s.todos.ListPendingTodosForNotification()
	if err != nil {
		return fmt.Errorf("list pending todos: %w", err)
	}
	now := s.currentTime()
	byUser := make(map[string][]repository.TodoModel)
	order := make([]string, 0)
	for i := range todos {
		todo := todos[i]
		if todo.Task.ID != "" && (!todo.Task.Enabled || todo.Task.Archived) {
			continue
		}
		recipient := todo.AssignedTo.String
		if recipient == "" {
			recipient = todo.Task.CreatedBy
		}
		if recipient == "" {
			continue
		}
		if _, ok := byUser[recipient]; !ok {
			order = append(order, recipient)
		}
		byUser[recipient] = append(byUser[recipient], todo)
	}

	for _, userID := range order {
		s.scanUser(ctx, userID, byUser[userID], now)
	}
	return nil
}

func (s *NotificationReminderService) scanUser(ctx context.Context, userID string, todos []repository.TodoModel, now time.Time) {
	setting, err := s.notifier.ResolveSetting(userID)
	if err != nil {
		logger.Warnf("load notification setting for user %s: %v", userID, err)
		return
	}
	if setting == nil || !setting.Enabled {
		return
	}
	dueSoonSetting, err := s.notifier.ResolveEventSetting(userID, types.NotificationEventTodoDueSoon)
	if err != nil {
		logger.Warnf("load due-soon setting for user %s: %v", userID, err)
		return
	}
	overdueSetting, err := s.notifier.ResolveEventSetting(userID, types.NotificationEventTodoOverdue)
	if err != nil {
		logger.Warnf("load overdue setting for user %s: %v", userID, err)
		return
	}
	digestSetting, err := s.notifier.ResolveEventSetting(userID, types.NotificationEventDailyDigest)
	if err != nil {
		logger.Warnf("load digest setting for user %s: %v", userID, err)
		return
	}
	timezone := s.userTimezone(userID)
	localNow := now.In(timeutil.LoadLocation(timezone))
	reminderLead := time.Duration(types.NotificationEventOptionInt(dueSoonOptions(dueSoonSetting), "lead_minutes", types.DefaultReminderLeadMinutes)) * time.Minute
	if reminderLead <= 0 {
		reminderLead = types.DefaultReminderLeadMinutes * time.Minute
	}
	overdueRepeatInterval := time.Duration(types.NotificationEventOptionInt(overdueOptions(overdueSetting), "repeat_interval_minutes", 0)) * time.Minute
	overdueMaxRepeats := types.NotificationEventOptionInt(overdueOptions(overdueSetting), "max_repeats", 3)

	for i := range todos {
		todo := todos[i]
		if todo.DueDate.IsZero() {
			continue
		}
		due := todo.DueDate.UTC()
		stage := ""
		kind := ""
		title := ""
		repeatIndex := 0
		if !now.Before(due) {
			stage = "overdue"
			kind = types.NotificationEventTodoOverdue
			title = "待办已逾期"
			if overdueSetting == nil || !overdueSetting.Enabled {
				continue
			}
			if overdueRepeatInterval > 0 && overdueMaxRepeats > 0 {
				repeatIndex = int(now.Sub(due) / overdueRepeatInterval)
				if repeatIndex > overdueMaxRepeats {
					continue
				}
			}
		} else if due.Sub(now) <= reminderLead {
			stage = "due_soon"
			kind = types.NotificationEventTodoDueSoon
			title = "待办即将到期"
			if dueSoonSetting == nil || !dueSoonSetting.Enabled {
				continue
			}
		} else {
			continue
		}
		key := fmt.Sprintf("todo:%s:%s:%s", todo.ID, stage, due.Format(time.RFC3339))
		if repeatIndex > 0 {
			key += fmt.Sprintf(":repeat:%d", repeatIndex)
		}
		label := reminderTodoLabel(&todo)
		dueText := timeutil.FormatInLocation(due, timezone, "2006-01-02 15:04 MST")
		var content string
		if stage == "overdue" {
			content = fmt.Sprintf("待办「%s」已逾期，截止时间：%s。", label, dueText)
		} else {
			content = fmt.Sprintf("待办「%s」将在 %s 到期。", label, dueText)
		}
		s.deliverOnce(ctx, userID, kind, key, title, content, now)
	}

	if digestSetting == nil || !digestSetting.Enabled || len(todos) == 0 {
		return
	}
	s.scanDigest(ctx, userID, digestSetting, todos, timezone, localNow, now)
}

func dueSoonOptions(setting *types.NotificationEventSetting) map[string]any {
	if setting == nil {
		return nil
	}
	return setting.Options
}

func overdueOptions(setting *types.NotificationEventSetting) map[string]any {
	if setting == nil {
		return nil
	}
	return setting.Options
}

func (s *NotificationReminderService) scanDigest(
	ctx context.Context,
	userID string,
	setting *types.NotificationEventSetting,
	todos []repository.TodoModel,
	timezone string,
	localNow time.Time,
	now time.Time,
) {
	options := setting.Options
	if options == nil {
		options = types.DefaultNotificationEventOptions(types.NotificationEventDailyDigest)
	}
	sendTimes, err := types.NormalizeNotificationSendTimes(types.NotificationEventOptionString(options, "send_times", types.DefaultDigestTime))
	if err != nil {
		sendTimes = []string{types.DefaultDigestTime}
	}
	currentMinutes := localNow.Hour()*60 + localNow.Minute()
	slot := ""
	for _, sendTime := range sendTimes {
		minutes, ok := parseClockTime(sendTime)
		if ok && currentMinutes >= minutes {
			slot = sendTime
		}
	}
	if slot == "" {
		return
	}
	includeOverdue := types.NotificationEventOptionBool(options, "include_overdue", true)
	includeUndated := types.NotificationEventOptionBool(options, "include_undated", true)
	maxItems := types.NotificationEventOptionInt(options, "max_items", types.DefaultDigestMaxItems)
	if maxItems <= 0 {
		maxItems = types.DefaultDigestMaxItems
	}
	filtered := make([]repository.TodoModel, 0, len(todos))
	for i := range todos {
		todo := todos[i]
		if !includeUndated && todo.DueDate.IsZero() {
			continue
		}
		if !includeOverdue && !todo.DueDate.IsZero() && !now.Before(todo.DueDate) {
			continue
		}
		filtered = append(filtered, todo)
	}
	if len(filtered) == 0 {
		return
	}
	localDate := localNow.Format("2006-01-02")
	key := fmt.Sprintf("digest:%s:%s:%s", userID, localDate, slot)
	content := buildDigestContent(filtered, timezone, now, maxItems)
	title := fmt.Sprintf("每日待办摘要（%s）", localDate)
	s.deliverOnce(ctx, userID, types.NotificationEventDailyDigest, key, title, content, now)
}

func (s *NotificationReminderService) deliverOnce(
	ctx context.Context,
	userID, kind, key, title, content string,
	now time.Time,
) bool {
	delivered, err := s.deliveries.HasDelivery(key)
	if err != nil {
		logger.Warnf("check notification delivery %s: %v", key, err)
		return false
	}
	if delivered {
		return false
	}
	results, sendErr := s.notifier.SendEvent(ctx, userID, kind, notification.Message{Title: title, Content: content})
	if sendErr != nil {
		logger.Warnf("scheduled notification delivery failed for user %s (%s): %v", userID, title, sendErr)
	}
	if !notificationDeliverySucceeded(results) {
		return false
	}
	if err := s.deliveries.RecordDelivery(userID, kind, key, now); err != nil {
		logger.Warnf("record notification delivery %s: %v", key, err)
	}
	return true
}

func (s *NotificationReminderService) userTimezone(userID string) string {
	if s.users != nil {
		if user, err := s.users.FindUserByID(userID); err == nil && user != nil && user.Timezone != "" {
			return user.Timezone
		}
	}
	return "UTC"
}

func reminderTodoLabel(todo *repository.TodoModel) string {
	label := todo.TaskName
	if label == "" {
		label = todo.Task.Name
	}
	if summary := strings.TrimSpace(todo.DisplaySummary.String); summary != "" {
		label += "（" + summary + "）"
	}
	return label
}

func buildDigestContent(todos []repository.TodoModel, timezone string, now time.Time, maxItems int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "你当前有 %d 项待办：\n", len(todos))
	limit := len(todos)
	if maxItems > 0 && limit > maxItems {
		limit = maxItems
	}
	for i := 0; i < limit; i++ {
		todo := todos[i]
		dueText := timeutil.FormatInLocation(todo.DueDate, timezone, "2006-01-02 15:04 MST")
		suffix := ""
		if !todo.DueDate.IsZero() && !now.Before(todo.DueDate) {
			suffix = " [已逾期]"
		}
		fmt.Fprintf(&b, "%d. %s（截止 %s）%s\n", i+1, reminderTodoLabel(&todo), dueText, suffix)
	}
	if remaining := len(todos) - limit; remaining > 0 {
		fmt.Fprintf(&b, "……另有 %d 项待办\n", remaining)
	}
	return strings.TrimRight(b.String(), "\n")
}

func (s *NotificationReminderService) currentTime() time.Time {
	if s.now != nil {
		return s.now().UTC()
	}
	return timeutil.Now()
}
