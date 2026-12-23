package service

import (
	"context"

	"github.com/dezhishen/now-and-again/backend/pkg/logger"
	"github.com/dezhishen/now-and-again/backend/pkg/notification"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

// notificationSender is the narrow delivery seam used by business services.
// Notification failures are best-effort: they must never roll back or block
// the underlying business action.
type notificationSender interface {
	SendEvent(ctx context.Context, userID, event string, message notification.Message) ([]types.NotificationSendResult, error)
}

func sendBestEffortNotification(ctx context.Context, sender notificationSender, event, userID, title, content string) bool {
	if sender == nil || userID == "" {
		return false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	results, err := sender.SendEvent(ctx, userID, event, notification.Message{Title: title, Content: content})
	if err != nil {
		logger.Warnf("notification delivery failed for user %s (%s): %v", userID, title, err)
	}
	return notificationDeliverySucceeded(results)
}

func notificationDeliverySucceeded(results []types.NotificationSendResult) bool {
	for _, result := range results {
		if result.Success {
			return true
		}
	}
	return false
}
