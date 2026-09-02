package handlers

import (
	"log"
	"net/http"
	"strconv"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/models"

	"github.com/gin-gonic/gin"
)

// GetKnowledgeBitByID handles GET /knowledge-bit/:id
// @Summary      Get knowledge bit by ID
// @Description  Returns a knowledge bit by its ID
// @Tags         knowledge-bits
// @Produce      json
// @Param        id   path      int  true  "Knowledge bit ID"
// @Success      200  {object}  models.KnowledgeBitFull
// @Failure      400  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /knowledge-bit/{id} [get]
func (h *Handler) GetKnowledgeBitByID(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.Atoi(idParam)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid knowledge bit ID"})
		return
	}

	full, err := h.App.KnowledgeBitsService.GetKnowledgeBitFull(c.Request.Context(), id)
	if err != nil {
		if ent.IsNotFound(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Knowledge bit not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, full)
}

// GetKnowledgeBitsByIDs handles POST /get-knowledge-bits
// @Summary      Get knowledge bits by IDs
// @Description  Returns multiple knowledge bits by their IDs
// @Tags         knowledge-bits
// @Accept       json
// @Produce      json
// @Param        request  body      IDsRequest  true  "List of knowledge bit IDs"
// @Success      200      {array}   models.KnowledgeBitFull
// @Failure      400      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /get-knowledge-bits [post]
func (h *Handler) GetKnowledgeBitsByIDs(c *gin.Context) {
	var req IDsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	fulls, err := h.App.KnowledgeBitsService.GetKnowledgeBitsFull(c.Request.Context(), req.IDs)
	if err != nil {
		if ent.IsNotFound(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Knowledge bits not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, fulls)
}

// NewKnowledgeBit handles POST /new-knowledge-bit
// @Summary      Create new knowledge bit
// @Description  Creates a new knowledge bit with optional parent relationship
// @Tags         knowledge-bits
// @Accept       json
// @Produce      json
// @Param        request  body      models.NewKnowledgeBitRequest  true  "Knowledge bit creation request"
// @Success      200      {object}  models.KnowledgeBitFull
// @Failure      400      {object}  map[string]string
// @Failure      404      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /new-knowledge-bit [post]
func (h *Handler) NewKnowledgeBit(c *gin.Context) {
	var req models.NewKnowledgeBitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx := c.Request.Context()
	full, err := h.App.KnowledgeBitsService.AddKnowledgeBit(ctx, req.KnowledgeBit, req.Parent)
	if err != nil {
		if ent.IsNotFound(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Parent container not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, full)
}

// UpdateKnowledgeBit handles PUT /update-knowledge-bit
// @Summary      Update knowledge bit
// @Description  Updates an existing knowledge bit by ID
// @Tags         knowledge-bits
// @Accept       json
// @Produce      json
// @Param        request  body      models.KnowledgeBitPartial  true  "Knowledge bit update request"
// @Success      200      {object}  models.KnowledgeBitFull
// @Failure      400      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /update-knowledge-bit [put]
func (h *Handler) UpdateKnowledgeBit(c *gin.Context) {
	var req models.KnowledgeBitPartial
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	full, err := h.App.KnowledgeBitsService.UpdateKnowledgeBit(c.Request.Context(), req)
	if err != nil {
		log.Printf("Error updating knowledge bit: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, full)
}

// PatchKnowledgeBitByID handles PATCH /knowledge-bit/:id
// @Summary      Patch knowledge bit by ID
// @Description  Partially updates a knowledge bit's name and/or value and/or notes
// @Tags         knowledge-bits
// @Accept       json
// @Produce      json
// @Param        id       path      int                           true  "Knowledge bit ID"
// @Param        request  body      PatchKnowledgeBitByIDRequest  true  "Fields to update"
// @Success      200      {object}  models.KnowledgeBitFull
// @Failure      400      {object}  map[string]string
// @Failure      404      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /knowledge-bit/{id} [patch]
func (h *Handler) PatchKnowledgeBitByID(c *gin.Context) {
	id, ok := parsePatchID(c, "knowledge bit")
	if !ok {
		return
	}

	var req PatchKnowledgeBitByIDRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	partial := models.KnowledgeBitPartial{ID: id, Notes: req.Notes, Value: req.Value, Extension: req.Extension}
	if req.Description != nil {
		partial.Name = req.Description
	}

	full, err := h.App.KnowledgeBitsService.UpdateKnowledgeBit(c.Request.Context(), partial)
	if err != nil {
		writePatchError(c, id, "knowledge bit", err)
		return
	}
	c.JSON(http.StatusOK, full)
}

// PatchKnowledgeBitByIDRequest represents optional fields for PATCH /knowledge-bit/:id
type PatchKnowledgeBitByIDRequest struct {
	Description *string `json:"description"`
	Value       *string `json:"value"`
	Notes       *string `json:"notes"`
	Extension   *string `json:"extension"`
}
