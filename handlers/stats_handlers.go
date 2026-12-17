package handlers

import (
	"net/http"
	"time"

	"arturgudiev/dashboard/models"
	"arturgudiev/dashboard/services"

	"github.com/gin-gonic/gin"
)

// StatsDayResponse is one local calendar day and its count.
type StatsDayResponse struct {
	Date  string `json:"date"`
	Value int    `json:"value"`
}

// TaskStatsResponse is done-task stats for a window. Tree is omitted when the window is longer than 7 days.
type TaskStatsResponse struct {
	Total int                        `json:"total"`
	Days  []StatsDayResponse         `json:"days"`
	Tree  *models.TaskReportTreeNode `json:"tree,omitempty"`
}

// SetStatsItemResponse is one set overlapping the window.
type SetStatsItemResponse struct {
	ID             int        `json:"id"`
	Name           string     `json:"name"`
	StartedAt      time.Time  `json:"started_at"`
	EndedAt        *time.Time `json:"ended_at,omitempty"`
	DoneSinceStart int        `json:"done_since_start"`
	Size           int        `json:"size"`
}

// SetStatsResponse is set stats for a window.
type SetStatsResponse struct {
	Total int                    `json:"total"`
	Days  []StatsDayResponse     `json:"days"`
	Sets  []SetStatsItemResponse `json:"sets"`
}

// GetTaskStats handles GET /stats/tasks
// @Summary      Done-task stats
// @Description  Counts tasks finished in [from, to). Days use the timezone offset of from. The report tree is included for a window of at most 7 days.
// @Tags         stats
// @Produce      json
// @Param        from  query     string  true  "Window start (RFC3339)"
// @Param        to    query     string  true  "Window end, exclusive (RFC3339)"
// @Success      200   {object}  handlers.TaskStatsResponse
// @Failure      400   {object}  map[string]string
// @Failure      403   {object}  map[string]string
// @Failure      500   {object}  map[string]string
// @Router       /stats/tasks [get]
func (h *Handler) GetTaskStats(c *gin.Context) {
	if _, ok := userIDFromContext(c); !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	from, to, ok := statsWindow(c)
	if !ok {
		return
	}
	stats, err := h.App.StatsService.Tasks(c.Request.Context(), from, to)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, TaskStatsResponse{
		Total: stats.Total,
		Days:  statsDays(stats.Days),
		Tree:  stats.Tree,
	})
}

// GetSetStats handles GET /stats/sets
// @Summary      Task-set stats
// @Description  Lists the current user's sets that overlap [from, to). An open set counts through today. Days use the timezone offset of from.
// @Tags         stats
// @Produce      json
// @Param        from  query     string  true  "Window start (RFC3339)"
// @Param        to    query     string  true  "Window end, exclusive (RFC3339)"
// @Success      200   {object}  handlers.SetStatsResponse
// @Failure      400   {object}  map[string]string
// @Failure      403   {object}  map[string]string
// @Failure      500   {object}  map[string]string
// @Router       /stats/sets [get]
func (h *Handler) GetSetStats(c *gin.Context) {
	userID, ok := userIDFromContext(c)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "access token required"})
		return
	}
	from, to, ok := statsWindow(c)
	if !ok {
		return
	}
	stats, err := h.App.StatsService.Sets(c.Request.Context(), userID, from, to)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	sets := make([]SetStatsItemResponse, 0, len(stats.Sets))
	for _, item := range stats.Sets {
		sets = append(sets, SetStatsItemResponse{
			ID:             item.Set.ID,
			Name:           item.Set.Name,
			StartedAt:      item.Set.StartedAt,
			EndedAt:        item.Set.EndedAt,
			DoneSinceStart: item.DoneSinceStart,
			Size:           item.Set.Size,
		})
	}
	c.JSON(http.StatusOK, SetStatsResponse{
		Total: stats.Total,
		Days:  statsDays(stats.Days),
		Sets:  sets,
	})
}

func statsWindow(c *gin.Context) (time.Time, time.Time, bool) {
	from, err := parseDoneTasksFrom(c.Query("from"))
	if err != nil || from == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "from must be RFC3339 or 'HH:mm DD-MM-YYYY'"})
		return time.Time{}, time.Time{}, false
	}
	to, err := parseDoneTasksFrom(c.Query("to"))
	if err != nil || to == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "to must be RFC3339 or 'HH:mm DD-MM-YYYY'"})
		return time.Time{}, time.Time{}, false
	}
	if !to.After(*from) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "to must be after from"})
		return time.Time{}, time.Time{}, false
	}
	return *from, *to, true
}

func statsDays(days []services.DayCount) []StatsDayResponse {
	out := make([]StatsDayResponse, 0, len(days))
	for _, day := range days {
		out = append(out, StatsDayResponse{Date: day.Date, Value: day.Value})
	}
	return out
}
