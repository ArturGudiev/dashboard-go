package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/tasksetstate"
	"arturgudiev/dashboard/models"
	"arturgudiev/dashboard/repositories"
	"arturgudiev/dashboard/services"

	"github.com/gin-gonic/gin"
)

// TaskSetResponse is one task set without user edges.
type TaskSetResponse struct {
	ID             int        `json:"id"`
	UserID         int        `json:"user_id"`
	Name           string     `json:"name"`
	Size           int        `json:"size"`
	BaselineCount  int        `json:"baseline_count"`
	StartedAt      time.Time  `json:"started_at"`
	EndedAt        *time.Time `json:"ended_at,omitempty"`
	DoneSinceStart   int        `json:"done_since_start"`
	DistractionCount int        `json:"distraction_count"`
	State            *string    `json:"state,omitempty"`
}

// TaskSetStateResponse is one mood segment inside a set.
type TaskSetStateResponse struct {
	Kind      string     `json:"kind"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
}

// TaskSetReportResponse is the task tree and the state timeline for a set.
type TaskSetReportResponse struct {
	Set    TaskSetResponse            `json:"set"`
	Tree   *models.TaskReportTreeNode `json:"tree"`
	States []TaskSetStateResponse     `json:"states"`
}

// StartTaskSetRequest is the body for POST /task-sets.
type StartTaskSetRequest struct {
	Name string `json:"name"`
	From string `json:"from"`
}

// SetTaskSetStateRequest is the body for POST /task-sets/current/state.
// An empty kind clears the current state.
type SetTaskSetStateRequest struct {
	Kind string `json:"kind"`
}

// AddTaskSetDistractionsRequest is the body for POST /task-sets/current/distractions.
type AddTaskSetDistractionsRequest struct {
	Delta int `json:"delta"`
}

func taskSetResponse(details *services.TaskSetDetails) *TaskSetResponse {
	if details == nil || details.Set == nil {
		return nil
	}
	set := details.Set
	response := &TaskSetResponse{
		ID:             set.ID,
		UserID:         set.UserID,
		Name:           set.Name,
		Size:           set.Size,
		BaselineCount:  set.BaselineCount,
		StartedAt:      set.StartedAt,
		EndedAt:        set.EndedAt,
		DoneSinceStart:   details.DoneSinceStart,
		DistractionCount: set.DistractionCount,
	}
	if details.StateKind != "" {
		kind := details.StateKind
		response.State = &kind
	}
	return response
}

// StartTaskSet handles POST /task-sets
// @Summary      Start a task set
// @Description  Opens a 25-task set for the current user. Refuses when one is already open. baseline_count matches GET /done-tasks for the optional from instant.
// @Tags         task sets
// @Accept       json
// @Produce      json
// @Param        request  body      StartTaskSetRequest  true  "Optional name and counter window"
// @Success      200      {object}  handlers.TaskSetResponse
// @Failure      400      {object}  map[string]string
// @Failure      403      {object}  map[string]string
// @Failure      409      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /task-sets [post]
func (h *Handler) StartTaskSet(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req StartTaskSetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	from, err := parseDoneTasksFrom(req.From)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "from must be RFC3339 or 'HH:mm DD-MM-YYYY'"})
		return
	}
	details, err := h.App.TaskSetService.Start(c.Request.Context(), userID, req.Name, from)
	if err != nil {
		writeTaskSetError(c, err)
		return
	}
	c.JSON(http.StatusOK, taskSetResponse(details))
}

// GetCurrentTaskSet handles GET /task-sets/current
// @Summary      Get the open task set
// @Description  Returns the current user's open set, or null when none is open
// @Tags         task sets
// @Produce      json
// @Success      200  {object}  handlers.TaskSetResponse
// @Failure      403  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /task-sets/current [get]
func (h *Handler) GetCurrentTaskSet(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	details, err := h.App.TaskSetService.Current(c.Request.Context(), userID)
	if err != nil {
		writeTaskSetError(c, err)
		return
	}
	c.JSON(http.StatusOK, taskSetResponse(details))
}

// ListTaskSets handles GET /task-sets
// @Summary      List recent closed task sets
// @Description  Returns the current user's recently closed sets, newest first
// @Tags         task sets
// @Produce      json
// @Param        limit  query     int  false  "Maximum rows (default 10, max 20)"
// @Success      200    {array}   handlers.TaskSetResponse
// @Failure      403    {object}  map[string]string
// @Failure      500    {object}  map[string]string
// @Router       /task-sets [get]
func (h *Handler) ListTaskSets(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	limit := 10
	if raw := c.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be an integer"})
			return
		}
		limit = parsed
	}
	rows, err := h.App.TaskSetService.Recent(c.Request.Context(), userID, limit)
	if err != nil {
		writeTaskSetError(c, err)
		return
	}
	response := make([]*TaskSetResponse, 0, len(rows))
	for _, row := range rows {
		response = append(response, taskSetResponse(row))
	}
	c.JSON(http.StatusOK, response)
}

// CloseTaskSet handles POST /task-sets/current/close
// @Summary      Close the open task set
// @Description  Ends the current user's open set and its current state segment
// @Tags         task sets
// @Produce      json
// @Success      200  {object}  handlers.TaskSetResponse
// @Failure      403  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /task-sets/current/close [post]
func (h *Handler) CloseTaskSet(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	details, err := h.App.TaskSetService.Close(c.Request.Context(), userID)
	if err != nil {
		writeTaskSetError(c, err)
		return
	}
	c.JSON(http.StatusOK, taskSetResponse(details))
}

// SetTaskSetState handles POST /task-sets/current/state
// @Summary      Set the open task set's state
// @Description  Records a state segment on the open set. An empty kind clears the current state.
// @Tags         task sets
// @Accept       json
// @Produce      json
// @Param        request  body      SetTaskSetStateRequest  true  "State kind"
// @Success      200      {object}  handlers.TaskSetResponse
// @Failure      400      {object}  map[string]string
// @Failure      403      {object}  map[string]string
// @Failure      404      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /task-sets/current/state [post]
func (h *Handler) SetTaskSetState(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req SetTaskSetStateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	kind := strings.TrimSpace(req.Kind)
	if kind != "" && tasksetstate.KindValidator(tasksetstate.Kind(kind)) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid kind"})
		return
	}
	details, err := h.App.TaskSetService.SetState(c.Request.Context(), userID, kind)
	if err != nil {
		writeTaskSetError(c, err)
		return
	}
	c.JSON(http.StatusOK, taskSetResponse(details))
}

// AddTaskSetDistractions handles POST /task-sets/current/distractions
// @Summary      Change the open set's distraction count
// @Description  Adds or subtracts one distraction on the current user's open set. The count stays at zero or above.
// @Tags         task sets
// @Accept       json
// @Produce      json
// @Param        request  body      AddTaskSetDistractionsRequest  true  "Delta of 1 or -1"
// @Success      200      {object}  handlers.TaskSetResponse
// @Failure      400      {object}  map[string]string
// @Failure      403      {object}  map[string]string
// @Failure      404      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /task-sets/current/distractions [post]
func (h *Handler) AddTaskSetDistractions(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req AddTaskSetDistractionsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	details, err := h.App.TaskSetService.AddDistractions(c.Request.Context(), userID, req.Delta)
	if err != nil {
		writeTaskSetError(c, err)
		return
	}
	c.JSON(http.StatusOK, taskSetResponse(details))
}

// GetTaskSetReport handles GET /task-sets/:id/report
// @Summary      Task set report
// @Description  Returns tasks finished during the set, grouped like a task report, plus the set's state segments
// @Tags         task sets
// @Produce      json
// @Param        id   path      int  true  "Task set ID"
// @Success      200  {object}  handlers.TaskSetReportResponse
// @Failure      400  {object}  map[string]string
// @Failure      403  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /task-sets/{id}/report [get]
func (h *Handler) GetTaskSetReport(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid task set ID"})
		return
	}
	report, err := h.App.TaskSetService.Report(c.Request.Context(), userID, id)
	if err != nil {
		writeTaskSetError(c, err)
		return
	}
	states := make([]TaskSetStateResponse, 0, len(report.States))
	for _, state := range report.States {
		states = append(states, TaskSetStateResponse{
			Kind:      string(state.Kind),
			StartedAt: state.StartedAt,
			EndedAt:   state.EndedAt,
		})
	}
	c.JSON(http.StatusOK, TaskSetReportResponse{
		Set:    *taskSetResponse(report.Details),
		Tree:   report.Tree,
		States: states,
	})
}

func writeTaskSetError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repositories.ErrTaskSetAlreadyOpen):
		c.JSON(http.StatusConflict, gin.H{"error": "a task set is already open"})
	case errors.Is(err, repositories.ErrNoOpenTaskSet):
		c.JSON(http.StatusNotFound, gin.H{"error": "no open task set"})
	case errors.Is(err, services.ErrTaskSetNameTooLong):
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is too long"})
	case errors.Is(err, services.ErrInvalidDistractionDelta):
		c.JSON(http.StatusBadRequest, gin.H{"error": "delta must be 1 or -1"})
	case ent.IsNotFound(err):
		c.JSON(http.StatusNotFound, gin.H{"error": "task set not found"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

func parseDoneTasksFrom(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		parsed, err = time.ParseInLocation("15:04 02-01-2006", raw, time.Local)
		if err != nil {
			return nil, err
		}
	}
	return &parsed, nil
}
