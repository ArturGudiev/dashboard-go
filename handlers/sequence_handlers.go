package handlers

import (
	"errors"
	"net/http"

	"arturgudiev/dashboard/services"

	"github.com/gin-gonic/gin"
)

type sequenceItemsQuery struct {
	Kind      string `form:"kind" binding:"required"`
	OwnerType string `form:"ownerType" binding:"required"`
	OwnerID   int    `form:"ownerId"`
}

type sequenceOwnersQuery struct {
	Kind string `form:"kind" binding:"required"`
}

type sequenceItemRefRequest struct {
	Type string `json:"type" binding:"required"`
	ID   int    `json:"id" binding:"required"`
}

type appendSequenceItemsRequest struct {
	Kind      string                   `json:"kind" binding:"required"`
	OwnerType string                   `json:"ownerType" binding:"required"`
	OwnerID   int                      `json:"ownerId"`
	Items     []sequenceItemRefRequest `json:"items" binding:"required"`
}

type deleteSequenceItemRequest struct {
	Kind      string `json:"kind" binding:"required"`
	OwnerType string `json:"ownerType" binding:"required"`
	OwnerID   int    `json:"ownerId"`
	ItemType  string `json:"itemType" binding:"required"`
	ItemID    int    `json:"itemId" binding:"required"`
}

// GetSequenceItems handles GET /sequence-items
// @Summary      List stack or queue items
// @Description  Returns tasks, problems, and questions in stack or queue order
// @Tags         sequences
// @Produce      json
// @Param        kind       query  string  true  "stack or queue"
// @Param        ownerType  query  string  true  "global, epic, story, or task"
// @Param        ownerId    query  int     false "0 for global"
// @Success      200  {object}  services.SequenceList
// @Failure      400  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /sequence-items [get]
func (h *Handler) GetSequenceItems(c *gin.Context) {
	var query sequenceItemsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	list, err := h.App.SequenceService.List(c.Request.Context(), query.Kind, query.OwnerType, query.OwnerID)
	if err != nil {
		writeSequenceError(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// GetSequenceOwners handles GET /sequence-owners
// @Summary      List containers that have a stack or queue
// @Tags         sequences
// @Produce      json
// @Param        kind  query  string  true  "stack or queue"
// @Success      200  {array}   services.SequenceOwner
// @Failure      400  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /sequence-owners [get]
func (h *Handler) GetSequenceOwners(c *gin.Context) {
	var query sequenceOwnersQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	owners, err := h.App.SequenceService.Owners(c.Request.Context(), query.Kind)
	if err != nil {
		writeSequenceError(c, err)
		return
	}
	c.JSON(http.StatusOK, owners)
}

// AppendSequenceItems handles POST /sequence-items
// @Summary      Append items to a stack or queue
// @Description  Skips items that are already in the list. Creates the container list on first append.
// @Tags         sequences
// @Accept       json
// @Produce      json
// @Param        body  body  appendSequenceItemsRequest  true  "Items to append"
// @Success      200  {object}  services.SequenceList
// @Failure      400  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /sequence-items [post]
func (h *Handler) AppendSequenceItems(c *gin.Context) {
	var body appendSequenceItemsRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	refs := make([]services.SequenceRef, 0, len(body.Items))
	for _, item := range body.Items {
		refs = append(refs, services.SequenceRef{Type: item.Type, ID: item.ID})
	}
	list, err := h.App.SequenceService.Append(c.Request.Context(), body.Kind, body.OwnerType, body.OwnerID, refs)
	if err != nil {
		writeSequenceError(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// DeleteSequenceItem handles DELETE /sequence-items
// @Summary      Remove one item from a stack or queue
// @Tags         sequences
// @Accept       json
// @Produce      json
// @Param        body  body  deleteSequenceItemRequest  true  "Item to remove"
// @Success      200  {object}  services.SequenceList
// @Failure      400  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /sequence-items [delete]
func (h *Handler) DeleteSequenceItem(c *gin.Context) {
	var body deleteSequenceItemRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	list, err := h.App.SequenceService.Remove(
		c.Request.Context(),
		body.Kind,
		body.OwnerType,
		body.OwnerID,
		body.ItemType,
		body.ItemID,
	)
	if err != nil {
		writeSequenceError(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

func writeSequenceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrSequenceInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrSequenceNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}
