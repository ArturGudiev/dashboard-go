package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/staterecord"
	"arturgudiev/dashboard/repositories"

	"github.com/gin-gonic/gin"
)

// StateRecordResponse is a work-state session without user edges or credentials.
type StateRecordResponse struct {
	ID                 int        `json:"id"`
	UserID             int        `json:"user_id"`
	Kind               string     `json:"kind"`
	StartedAt          time.Time  `json:"started_at"`
	PausedAt           *time.Time `json:"paused_at,omitempty"`
	AccumulatedPauseMs int64      `json:"accumulated_pause_ms"`
	EndedAt            *time.Time `json:"ended_at,omitempty"`
	DurationMs         *int64     `json:"duration_ms,omitempty"`
}

func stateRecordResponse(record *ent.StateRecord) *StateRecordResponse {
	if record == nil {
		return nil
	}
	return &StateRecordResponse{
		ID:                 record.ID,
		UserID:             record.UserID,
		Kind:               string(record.Kind),
		StartedAt:          record.StartedAt,
		PausedAt:           record.PausedAt,
		AccumulatedPauseMs: record.AccumulatedPauseMs,
		EndedAt:            record.EndedAt,
		DurationMs:         record.DurationMs,
	}
}

// StartStateRecordRequest is the body for POST /state-records.
type StartStateRecordRequest struct {
	Kind string `json:"kind" binding:"required"`
}

// GetCurrentStateRecord handles GET /state-records/current
// @Summary      Get the open work-state session
// @Description  Returns the current user's open state record, or null when none is running
// @Tags         state records
// @Produce      json
// @Success      200  {object}  handlers.StateRecordResponse
// @Failure      403  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /state-records/current [get]
func (h *Handler) GetCurrentStateRecord(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	record, err := h.App.StateRecordsRepository.Current(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stateRecordResponse(record))
}

// StartStateRecord handles POST /state-records
// @Summary      Start a work-state session
// @Description  Closes any open session for the current user, then starts the given kind
// @Tags         state records
// @Accept       json
// @Produce      json
// @Param        request  body      StartStateRecordRequest  true  "State kind"
// @Success      200      {object}  handlers.StateRecordResponse
// @Failure      400      {object}  map[string]string
// @Failure      403      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /state-records [post]
func (h *Handler) StartStateRecord(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req StartStateRecordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	kind := staterecord.Kind(req.Kind)
	if err := staterecord.KindValidator(kind); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid kind"})
		return
	}
	record, err := h.App.StateRecordsRepository.Start(c.Request.Context(), userID, kind)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stateRecordResponse(record))
}

// PauseStateRecord handles POST /state-records/current/pause
// @Summary      Pause the open work-state session
// @Description  Freezes the current user's open state timer. Pausing again is a no-op.
// @Tags         state records
// @Produce      json
// @Success      200  {object}  handlers.StateRecordResponse
// @Failure      403  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /state-records/current/pause [post]
func (h *Handler) PauseStateRecord(c *gin.Context) {
	h.mutateOpenStateRecord(c, h.App.StateRecordsRepository.Pause)
}

// ResumeStateRecord handles POST /state-records/current/resume
// @Summary      Resume the open work-state session
// @Description  Continues a paused state timer. Resuming a running timer is a no-op.
// @Tags         state records
// @Produce      json
// @Success      200  {object}  handlers.StateRecordResponse
// @Failure      403  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /state-records/current/resume [post]
func (h *Handler) ResumeStateRecord(c *gin.Context) {
	h.mutateOpenStateRecord(c, h.App.StateRecordsRepository.Resume)
}

// StopStateRecord handles POST /state-records/current/stop
// @Summary      Stop the open work-state session
// @Description  Closes the current user's open state record and stores its duration, excluding paused time
// @Tags         state records
// @Produce      json
// @Success      200  {object}  handlers.StateRecordResponse
// @Failure      403  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /state-records/current/stop [post]
func (h *Handler) StopStateRecord(c *gin.Context) {
	h.mutateOpenStateRecord(c, h.App.StateRecordsRepository.Stop)
}

func (h *Handler) mutateOpenStateRecord(
	c *gin.Context,
	mutate func(ctx context.Context, userID int) (*ent.StateRecord, error),
) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	record, err := mutate(c.Request.Context(), userID)
	if errors.Is(err, repositories.ErrNoOpenStateRecord) {
		c.JSON(http.StatusNotFound, gin.H{"error": "no open state record"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stateRecordResponse(record))
}

func userIDFromContext(c *gin.Context) (int, bool) {
	value, ok := c.Get("userID")
	if !ok {
		return 0, false
	}
	id, ok := value.(int)
	return id, ok
}
