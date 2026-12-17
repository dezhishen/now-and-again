package handler

import (
	"errors"
	"io"

	"github.com/gin-gonic/gin"

	"github.com/dezhishen/now-and-again/backend/pkg/contracts"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

type NotificationHandlers struct {
	Svc contracts.NotificationContract
}

func (h *NotificationHandlers) ListChannelPlugins(c *gin.Context) {
	ok(c, h.Svc.ListChannelPlugins(userCtx(c)))
}

func (h *NotificationHandlers) ListChannels(c *gin.Context) {
	list, err := h.Svc.ListChannels(userCtx(c))
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, list)
}

func (h *NotificationHandlers) CreateChannel(c *gin.Context) {
	req, err := bindJSON[types.NotificationChannelInput](c)
	if err != nil {
		validationError(c, err)
		return
	}
	channel, err := h.Svc.CreateChannel(userCtx(c), *req)
	if err != nil {
		serverError(c, err)
		return
	}
	created(c, channel)
}

func (h *NotificationHandlers) UpdateChannel(c *gin.Context) {
	channelID, err := paramUUID(c, "channel_id")
	if err != nil {
		badRequest(c, "invalid channel_id")
		return
	}
	req, err := bindJSON[types.NotificationChannelInput](c)
	if err != nil {
		validationError(c, err)
		return
	}
	channel, err := h.Svc.UpdateChannel(userCtx(c), channelID.String(), *req)
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, channel)
}

func (h *NotificationHandlers) DeleteChannel(c *gin.Context) {
	channelID, err := paramUUID(c, "channel_id")
	if err != nil {
		badRequest(c, "invalid channel_id")
		return
	}
	if err := h.Svc.DeleteChannel(userCtx(c), channelID.String()); err != nil {
		serverError(c, err)
		return
	}
	ok(c, gin.H{"deleted": true})
}

func (h *NotificationHandlers) TestChannel(c *gin.Context) {
	channelID, err := paramUUID(c, "channel_id")
	if err != nil {
		badRequest(c, "invalid channel_id")
		return
	}
	req, err := bindJSON[types.NotificationChannelTestRequest](c)
	if err != nil && !errors.Is(err, io.EOF) {
		validationError(c, err)
		return
	}
	if req == nil {
		req = &types.NotificationChannelTestRequest{}
	}
	result, err := h.Svc.TestChannel(userCtx(c), channelID.String(), *req)
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, result)
}

func (h *NotificationHandlers) GetFamilySetting(c *gin.Context) {
	setting, err := h.Svc.GetFamilySetting(userCtx(c))
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, setting)
}

func (h *NotificationHandlers) PutFamilySetting(c *gin.Context) {
	req, err := bindJSON[types.NotificationSettingInput](c)
	if err != nil {
		validationError(c, err)
		return
	}
	setting, err := h.Svc.PutFamilySetting(userCtx(c), *req)
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, setting)
}

func (h *NotificationHandlers) GetTaskSetting(c *gin.Context) {
	taskID, err := paramUUID(c, "task_id")
	if err != nil {
		badRequest(c, "invalid task_id")
		return
	}
	setting, err := h.Svc.GetTaskSetting(userCtx(c), taskID)
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, setting)
}

func (h *NotificationHandlers) PutTaskSetting(c *gin.Context) {
	taskID, err := paramUUID(c, "task_id")
	if err != nil {
		badRequest(c, "invalid task_id")
		return
	}
	req, err := bindJSON[types.NotificationSettingInput](c)
	if err != nil {
		validationError(c, err)
		return
	}
	setting, err := h.Svc.PutTaskSetting(userCtx(c), taskID, *req)
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, setting)
}
