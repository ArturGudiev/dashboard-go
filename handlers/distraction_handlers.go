package handlers

import (
	"errors"
	"net/http"

	"arturgudiev/dashboard/services"

	"github.com/gin-gonic/gin"
)

type createDistractionRequest struct {
	DurationMs  int64  `json:"duration_ms"`
	Description string `json:"description"`
}

// ListDistractions handles GET /distractions
// @Summary      List distractions in a time window
// @Description  Returns distractions whose created_at is in [from, to), plus count and total duration
// @Tags         distractions
// @Produce      json
// @Param        from  query     string  true  "Window start (RFC3339)"
// @Param        to    query     string  true  "Window end, exclusive (RFC3339)"
// @Success      200   {object}  services.DistractionWindow
// @Failure      400   {object}  map[string]string
// @Failure      500   {object}  map[string]string
// @Router       /distractions [get]
func (h *Handler) ListDistractions(c *gin.Context) {
	from, to, ok := statsWindow(c)
	if !ok {
		return
	}
	window, err := h.App.DistractionService.List(c.Request.Context(), from, to)
	if err != nil {
		writeDistractionError(c, err)
		return
	}
	c.JSON(http.StatusOK, window)
}

// CreateDistraction handles POST /distractions
// @Summary      Record a distraction
// @Description  Creates a distraction with the given duration and description. created_at is set to now.
// @Tags         distractions
// @Accept       json
// @Produce      json
// @Param        body  body      createDistractionRequest  true  "Duration in milliseconds and description"
// @Success      200   {object}  services.DistractionView
// @Failure      400   {object}  map[string]string
// @Failure      500   {object}  map[string]string
// @Router       /distractions [post]
func (h *Handler) CreateDistraction(c *gin.Context) {
	var body createDistractionRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	item, err := h.App.DistractionService.Add(c.Request.Context(), body.DurationMs, body.Description)
	if err != nil {
		writeDistractionError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func writeDistractionError(c *gin.Context, err error) {
	if errors.Is(err, services.ErrDistractionInvalid) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
}
