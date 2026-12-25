package handlers

import (
	"errors"
	"net/http"
	"strings"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/schema"
	"arturgudiev/dashboard/repositories"
	"arturgudiev/dashboard/services"

	"github.com/gin-gonic/gin"
)

type startWorkLineRequest struct {
	ContainerType string                      `json:"container_type"`
	ContainerID   int                         `json:"container_id"`
	Storage       []services.WorkLineItemRef  `json:"storage"`
}

type workLineStateRequest struct {
	Kind string `json:"kind"`
}

type workLineStorageRequest struct {
	Items []services.WorkLineItemRef `json:"items"`
}

type workLinePlaceRequest struct {
	Type string `json:"type"`
	ID   int    `json:"id"`
}

type workLineTaskRequest struct {
	Description string `json:"description"`
	Done        bool   `json:"done"`
	Work        bool   `json:"work"`
}

type workLineQueueAddRequest struct {
	Description string `json:"description"`
}

type workLineQueueItemRequest struct {
	ID int `json:"id"`
}

type workLineFinishRequest struct {
	Type string `json:"type"`
	ID   int    `json:"id"`
	Text string `json:"text"`
}

type workLineDistractionRequest struct {
	DurationMs  int64  `json:"duration_ms"`
	Description string `json:"description"`
}

// StartWorkLine handles POST /work-lines
// @Summary      Start a work line
// @Description  Opens a timeline session for a task, problem, or question. Refuses when one is already open.
// @Tags         work lines
// @Accept       json
// @Produce      json
// @Param        request  body      startWorkLineRequest  true  "Container and optional storage items"
// @Success      200      {object}  services.WorkLineSnapshot
// @Failure      400      {object}  map[string]string
// @Failure      403      {object}  map[string]string
// @Failure      409      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /work-lines [post]
func (h *Handler) StartWorkLine(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req startWorkLineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	containerType, err := services.ParseWorkLineContainerType(req.ContainerType)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	snapshot, err := h.App.WorkLineService.Start(c.Request.Context(), userID, containerType, req.ContainerID, req.Storage)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// GetCurrentWorkLine handles GET /work-lines/current
// @Summary      Get the open work line
// @Description  Returns the current user's open line, or null when none is open
// @Tags         work lines
// @Produce      json
// @Success      200  {object}  services.WorkLineSnapshot
// @Failure      403  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /work-lines/current [get]
func (h *Handler) GetCurrentWorkLine(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	snapshot, err := h.App.WorkLineService.Current(c.Request.Context(), userID)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// CloseWorkLine handles POST /work-lines/current/close
// @Summary      Close the open work line
// @Tags         work lines
// @Produce      json
// @Success      200  {object}  services.WorkLineSnapshot
// @Failure      403  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /work-lines/current/close [post]
func (h *Handler) CloseWorkLine(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	snapshot, err := h.App.WorkLineService.Close(c.Request.Context(), userID)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// SetWorkLineState handles POST /work-lines/current/state
// @Summary      Set the current work line state
// @Tags         work lines
// @Accept       json
// @Produce      json
// @Param        request  body      workLineStateRequest  true  "State kind, or empty to clear"
// @Success      200      {object}  services.WorkLineSnapshot
// @Router       /work-lines/current/state [post]
func (h *Handler) SetWorkLineState(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req workLineStateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	snapshot, err := h.App.WorkLineService.SetState(c.Request.Context(), userID, req.Kind)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// AddWorkLineStorage handles POST /work-lines/current/storage
// @Summary      Add items to the work line storage
// @Tags         work lines
// @Accept       json
// @Produce      json
// @Param        request  body      workLineStorageRequest  true  "Items from the line container"
// @Success      200      {object}  services.WorkLineSnapshot
// @Router       /work-lines/current/storage [post]
func (h *Handler) AddWorkLineStorage(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req workLineStorageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	snapshot, err := h.App.WorkLineService.AddStorage(c.Request.Context(), userID, req.Items)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// PlaceWorkLineItem handles POST /work-lines/current/place
// @Summary      Place a storage item onto the work line
// @Tags         work lines
// @Accept       json
// @Produce      json
// @Param        request  body      workLinePlaceRequest  true  "Storage item to start"
// @Success      200      {object}  services.WorkLineSnapshot
// @Router       /work-lines/current/place [post]
func (h *Handler) PlaceWorkLineItem(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req workLinePlaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	itemType, err := services.ParseWorkLineItemType(req.Type)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	snapshot, err := h.App.WorkLineService.Place(c.Request.Context(), userID, itemType, req.ID)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// StartWorkLineItem handles POST /work-lines/current/start
// @Summary      Start an existing item on the work line
// @Description  Makes an existing container item, including a subtask, the active item so its own subtasks can be added.
// @Tags         work lines
// @Accept       json
// @Produce      json
// @Param        request  body      workLinePlaceRequest  true  "Item to start"
// @Success      200      {object}  services.WorkLineSnapshot
// @Router       /work-lines/current/start [post]
func (h *Handler) StartWorkLineItem(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req workLinePlaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	itemType, err := services.ParseWorkLineItemType(req.Type)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	snapshot, err := h.App.WorkLineService.StartItem(c.Request.Context(), userID, itemType, req.ID)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// CreateWorkLineTask handles POST /work-lines/current/tasks
// @Summary      Create a task on the work line
// @Description  Creates a task on the launch container, or under the active item. done finishes it immediately. work starts it as the active item.
// @Tags         work lines
// @Accept       json
// @Produce      json
// @Param        request  body      workLineTaskRequest  true  "Task text and flags"
// @Success      200      {object}  services.WorkLineSnapshot
// @Router       /work-lines/current/tasks [post]
func (h *Handler) CreateWorkLineTask(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req workLineTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	snapshot, err := h.App.WorkLineService.CreateTask(c.Request.Context(), userID, services.CreateWorkLineTaskInput{
		Description: req.Description,
		Done:        req.Done,
		Work:        req.Work,
	})
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	if req.Done {
		h.notifyDoneTasksChanged()
	}
	c.JSON(http.StatusOK, snapshot)
}

// AddWorkLineQueueTask handles POST /work-lines/current/queue
// @Summary      Add a task to the work line task list
// @Description  Creates a task on the line container and holds it until it is finished or started.
// @Tags         work lines
// @Accept       json
// @Produce      json
// @Param        request  body      workLineQueueAddRequest  true  "Task text"
// @Success      200      {object}  services.WorkLineSnapshot
// @Router       /work-lines/current/queue [post]
func (h *Handler) AddWorkLineQueueTask(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req workLineQueueAddRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	snapshot, err := h.App.WorkLineService.AddQueueTask(c.Request.Context(), userID, req.Description)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// FinishWorkLineQueueTask handles POST /work-lines/current/queue/finish
// @Summary      Finish a task from the work line task list
// @Description  Finishes the queued task and places it on the line immediately.
// @Tags         work lines
// @Accept       json
// @Produce      json
// @Param        request  body      workLineQueueItemRequest  true  "Queue item id"
// @Success      200      {object}  services.WorkLineSnapshot
// @Router       /work-lines/current/queue/finish [post]
func (h *Handler) FinishWorkLineQueueTask(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req workLineQueueItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	snapshot, err := h.App.WorkLineService.FinishQueueTask(c.Request.Context(), userID, req.ID)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	h.notifyDoneTasksChanged()
	c.JSON(http.StatusOK, snapshot)
}

// WorkWorkLineQueueTask handles POST /work-lines/current/queue/work
// @Summary      Start a task from the work line task list
// @Description  Starts the queued task on the line so its subtasks can be added.
// @Tags         work lines
// @Accept       json
// @Produce      json
// @Param        request  body      workLineQueueItemRequest  true  "Queue item id"
// @Success      200      {object}  services.WorkLineSnapshot
// @Router       /work-lines/current/queue/work [post]
func (h *Handler) WorkWorkLineQueueTask(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req workLineQueueItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	snapshot, err := h.App.WorkLineService.WorkQueueTask(c.Request.Context(), userID, req.ID)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

// FinishWorkLineItem handles POST /work-lines/current/finish
// @Summary      Finish an item on the work line
// @Tags         work lines
// @Accept       json
// @Produce      json
// @Param        request  body      workLineFinishRequest  true  "Item to finish, plus solution or answer when needed"
// @Success      200      {object}  services.WorkLineSnapshot
// @Router       /work-lines/current/finish [post]
func (h *Handler) FinishWorkLineItem(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req workLineFinishRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	itemType, err := services.ParseWorkLineItemType(req.Type)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	snapshot, err := h.App.WorkLineService.FinishItem(c.Request.Context(), userID, itemType, req.ID, req.Text)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	if itemType == schema.ContainerTypeTask {
		h.notifyDoneTasksChanged()
	}
	c.JSON(http.StatusOK, snapshot)
}

// AddWorkLineDistraction handles POST /work-lines/current/distractions
// @Summary      Record a distraction on the work line
// @Tags         work lines
// @Accept       json
// @Produce      json
// @Param        request  body      workLineDistractionRequest  true  "Duration and optional description"
// @Success      200      {object}  services.WorkLineSnapshot
// @Router       /work-lines/current/distractions [post]
func (h *Handler) AddWorkLineDistraction(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	var req workLineDistractionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	snapshot, err := h.App.WorkLineService.AddDistraction(c.Request.Context(), userID, req.DurationMs, req.Description)
	if err != nil {
		writeWorkLineError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

func writeWorkLineError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repositories.ErrWorkLineAlreadyOpen):
		c.JSON(http.StatusConflict, gin.H{"error": "a work line is already open"})
	case errors.Is(err, repositories.ErrNoOpenWorkLine):
		c.JSON(http.StatusNotFound, gin.H{"error": "no open work line"})
	case errors.Is(err, repositories.ErrWorkLineStorageMissing):
		c.JSON(http.StatusNotFound, gin.H{"error": "item is not in line storage"})
	case errors.Is(err, repositories.ErrWorkLineQueueMissing):
		c.JSON(http.StatusNotFound, gin.H{"error": "task is not in the line task list"})
	case errors.Is(err, services.ErrWorkLineInvalidContainer),
		errors.Is(err, services.ErrWorkLineInvalidItem),
		errors.Is(err, services.ErrWorkLineItemNotInScope),
		errors.Is(err, services.ErrWorkLineItemDone),
		errors.Is(err, services.ErrWorkLineDescriptionEmpty),
		errors.Is(err, services.ErrWorkLineFinishNeedsText),
		errors.Is(err, services.ErrDistractionInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case ent.IsNotFound(err):
		c.JSON(http.StatusNotFound, gin.H{"error": "item not found"})
	default:
		if err != nil && strings.Contains(err.Error(), "invalid enum value") {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}
