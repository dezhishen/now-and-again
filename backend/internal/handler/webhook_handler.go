package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/dezhishen/now-and-again/backend/pkg/contracts"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

type WebhookHandlers struct {
	Svc contracts.WebhookContract
}

func (h *WebhookHandlers) ListFamily(c *gin.Context) {
	list, err := h.Svc.ListFamily(userCtx(c))
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, list)
}

func (h *WebhookHandlers) ReplaceFamily(c *gin.Context) {
	req, err := bindJSON[types.ReplaceWebhooksRequest](c)
	if err != nil {
		validationError(c, err)
		return
	}
	list, err := h.Svc.ReplaceFamily(userCtx(c), req.Webhooks)
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, list)
}

func (h *WebhookHandlers) ListTask(c *gin.Context) {
	taskID, err := paramUUID(c, "task_id")
	if err != nil {
		badRequest(c, "invalid task_id")
		return
	}
	list, err := h.Svc.ListTask(userCtx(c), taskID)
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, list)
}

func (h *WebhookHandlers) ReplaceTask(c *gin.Context) {
	taskID, err := paramUUID(c, "task_id")
	if err != nil {
		badRequest(c, "invalid task_id")
		return
	}
	req, err := bindJSON[types.ReplaceWebhooksRequest](c)
	if err != nil {
		validationError(c, err)
		return
	}
	list, err := h.Svc.ReplaceTask(userCtx(c), taskID, req.Webhooks)
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, list)
}
