package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"arturgudiev/dashboard/models"
	"arturgudiev/dashboard/services"

	"github.com/gin-gonic/gin"
)

type createInboxItemRequest struct {
	ItemType    string `json:"itemType" binding:"required"`
	Description string `json:"description" binding:"required"`
}

type moveInboxItemsRequest struct {
	IDs    []int                       `json:"ids" binding:"required"`
	Parent models.ContainerDescription `json:"parent" binding:"required"`
}

// ListInbox handles GET /inbox
// @Summary      List inbox items
// @Description  Temporary tasks, questions, and problems that do not belong to a container yet
// @Tags         inbox
// @Produce      json
// @Success      200  {array}   services.InboxItemView
// @Failure      500  {object}  map[string]string
// @Router       /inbox [get]
func (h *Handler) ListInbox(c *gin.Context) {
	items, err := h.App.InboxService.List(c.Request.Context())
	if err != nil {
		writeInboxError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// CreateInboxItem handles POST /inbox
// @Summary      Capture an inbox item
// @Tags         inbox
// @Accept       json
// @Produce      json
// @Param        body  body  createInboxItemRequest  true  "Item to capture"
// @Success      200  {object}  services.InboxItemView
// @Failure      400  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /inbox [post]
func (h *Handler) CreateInboxItem(c *gin.Context) {
	var body createInboxItemRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	item, err := h.App.InboxService.Add(c.Request.Context(), body.ItemType, body.Description)
	if err != nil {
		writeInboxError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

// DeleteInboxItem handles DELETE /inbox/:id
// @Summary      Discard an inbox item
// @Tags         inbox
// @Produce      json
// @Param        id  path  int  true  "Inbox item id"
// @Success      200  {object}  map[string]bool
// @Failure      400  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /inbox/{id} [delete]
func (h *Handler) DeleteInboxItem(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid inbox item id"})
		return
	}
	if err := h.App.InboxService.Delete(c.Request.Context(), id); err != nil {
		writeInboxError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// MoveInboxItems handles POST /inbox/move
// @Summary      Move inbox items into a container
// @Description  Creates a real task, question, or problem under the epic, story, or task, then removes the inbox item
// @Tags         inbox
// @Accept       json
// @Produce      json
// @Param        body  body  moveInboxItemsRequest  true  "Items and destination"
// @Success      200  {object}  services.InboxMoveResult
// @Failure      400  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /inbox/move [post]
func (h *Handler) MoveInboxItems(c *gin.Context) {
	var body moveInboxItemsRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	result, err := h.App.InboxService.Move(c.Request.Context(), body.IDs, body.Parent)
	if err != nil {
		writeInboxError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// SearchContainers handles GET /container-search
// @Summary      Autocomplete epics, stories, and tasks
// @Description  Matches a description fragment, a bare id, or a reference such as "task 1354"
// @Tags         inbox
// @Produce      json
// @Param        q  query  string  true  "Description or container reference"
// @Success      200  {array}   services.ContainerMatch
// @Failure      500  {object}  map[string]string
// @Router       /container-search [get]
func (h *Handler) SearchContainers(c *gin.Context) {
	matches, err := h.App.InboxService.SearchContainers(c.Request.Context(), c.Query("q"))
	if err != nil {
		writeInboxError(c, err)
		return
	}
	c.JSON(http.StatusOK, matches)
}

func writeInboxError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrInboxInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrInboxNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}
