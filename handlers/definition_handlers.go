package handlers

import (
	"log"
	"net/http"
	"strconv"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/models"

	"github.com/gin-gonic/gin"
)

// GetDefinitionByID handles GET /definition/:id
// @Summary      Get definition by ID
// @Description  Returns a definition by its ID
// @Tags         definitions
// @Produce      json
// @Param        id   path      int  true  "Definition ID"
// @Success      200  {object}  models.DefinitionFull
// @Failure      400  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /definition/{id} [get]
func (h *Handler) GetDefinitionByID(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.Atoi(idParam)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid definition ID"})
		return
	}

	full, err := h.App.DefinitionsService.GetDefinitionFull(c.Request.Context(), id)
	if err != nil {
		if ent.IsNotFound(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Definition not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, full)
}

// GetDefinitionsByIDs handles POST /get-definitions
// @Summary      Get definitions by IDs
// @Description  Returns multiple definitions by their IDs
// @Tags         definitions
// @Accept       json
// @Produce      json
// @Param        request  body      IDsRequest  true  "List of definition IDs"
// @Success      200      {array}   models.DefinitionFull
// @Failure      400      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /get-definitions [post]
func (h *Handler) GetDefinitionsByIDs(c *gin.Context) {
	var req IDsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	fulls, err := h.App.DefinitionsService.GetDefinitionsFull(c.Request.Context(), req.IDs)
	if err != nil {
		if ent.IsNotFound(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Definitions not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, fulls)
}

// NewDefinition handles POST /new-definition
// @Summary      Create new definition
// @Description  Creates a new definition with optional parent relationship
// @Tags         definitions
// @Accept       json
// @Produce      json
// @Param        request  body      models.NewDefinitionRequest  true  "Definition creation request"
// @Success      200      {object}  models.DefinitionFull
// @Failure      400      {object}  map[string]string
// @Failure      404      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /new-definition [post]
func (h *Handler) NewDefinition(c *gin.Context) {
	var req models.NewDefinitionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx := c.Request.Context()
	full, err := h.App.DefinitionsService.AddDefinition(ctx, req.Definition, req.Parent)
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

// UpdateDefinition handles PUT /update-definition
// @Summary      Update definition
// @Description  Updates an existing definition by ID
// @Tags         definitions
// @Accept       json
// @Produce      json
// @Param        request  body      models.DefinitionPartial  true  "Definition update request"
// @Success      200      {object}  models.DefinitionFull
// @Failure      400      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /update-definition [put]
func (h *Handler) UpdateDefinition(c *gin.Context) {
	var req models.DefinitionPartial
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	full, err := h.App.DefinitionsService.UpdateDefinition(c.Request.Context(), req)
	if err != nil {
		log.Printf("Error updating definition: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, full)
}

// PatchDefinitionByID handles PATCH /definition/:id
// @Summary      Patch definition by ID
// @Description  Partially updates a definition's name and/or value and/or notes
// @Tags         definitions
// @Accept       json
// @Produce      json
// @Param        id       path      int                        true  "Definition ID"
// @Param        request  body      PatchDefinitionByIDRequest  true  "Fields to update"
// @Success      200      {object}  models.DefinitionFull
// @Failure      400      {object}  map[string]string
// @Failure      404      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /definition/{id} [patch]
func (h *Handler) PatchDefinitionByID(c *gin.Context) {
	id, ok := parsePatchID(c, "definition")
	if !ok {
		return
	}

	var req PatchDefinitionByIDRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	partial := models.DefinitionPartial{ID: id, Notes: req.Notes, Value: req.Value}
	if req.Description != nil {
		partial.Name = req.Description
	}

	full, err := h.App.DefinitionsService.UpdateDefinition(c.Request.Context(), partial)
	if err != nil {
		writePatchError(c, id, "definition", err)
		return
	}
	c.JSON(http.StatusOK, full)
}

// PatchDefinitionByIDRequest represents optional fields for PATCH /definition/:id
type PatchDefinitionByIDRequest struct {
	Description *string `json:"description"`
	Value       *string `json:"value"`
	Notes       *string `json:"notes"`
}
