package services

import (
	"context"
	"time"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/schema"
	"arturgudiev/dashboard/models"
	"arturgudiev/dashboard/repositories"
)

// DayCount is how many tasks or sets fall on one local calendar day.
type DayCount struct {
	Date  string
	Value int
}

// TaskWindowStats is the done-task total, per-day counts, and the report tree for a short window.
type TaskWindowStats struct {
	Total int
	Days  []DayCount
	Tree  *models.TaskReportTreeNode
}

// SetWindowItem is one set that overlaps the requested window.
type SetWindowItem struct {
	Set            *ent.TaskSet
	DoneSinceStart int
}

// SetWindowStats is the distinct sets in a window and how many overlap each day.
type SetWindowStats struct {
	Total int
	Days  []DayCount
	Sets  []SetWindowItem
}

// StatsService builds task and set stats for a local time window.
type StatsService struct {
	tasks      *TasksRepository
	sets       *repositories.TaskSetsRepository
	containers *ContainerService
}

func NewStatsService(
	tasks *TasksRepository,
	sets *repositories.TaskSetsRepository,
	containers *ContainerService,
) *StatsService {
	return &StatsService{tasks: tasks, sets: sets, containers: containers}
}

// Tasks returns tasks finished in [from, to). The tree is included for a window of at most 7 days.
func (s *StatsService) Tasks(ctx context.Context, from, to time.Time) (*TaskWindowStats, error) {
	tasks, err := s.tasks.ListDoneTasksInRange(ctx, from, to)
	if err != nil {
		return nil, err
	}
	total, days := taskDayCounts(tasks, from, to)
	stats := &TaskWindowStats{Total: total, Days: days}
	if len(days) > 7 || len(tasks) == 0 {
		return stats, nil
	}
	sortTasksByFinishedDateTime(tasks)
	leaves := make([]reportLeaf, 0, len(tasks))
	for _, task := range tasks {
		path := s.containers.GetParentsPathDescriptions(ctx, schema.ContainerTypeTask, task.ID)
		var parents []string
		if len(path) > 1 {
			parents = make([]string, 0, len(path)-1)
			for i := len(path) - 1; i >= 1; i-- {
				parents = append(parents, path[i])
			}
		}
		leaves = append(leaves, reportLeaf{
			Parents: parents,
			Line:    taskStringForReport(task),
		})
	}
	stats.Tree = buildTaskSetReportTree("Done tasks", leaves)
	return stats, nil
}

// Sets returns the current user's sets that overlap [from, to).
// An open set counts on today and earlier days, not on a future day.
func (s *StatsService) Sets(ctx context.Context, userID int, from, to time.Time) (*SetWindowStats, error) {
	rows, err := s.sets.Overlapping(ctx, userID, from, to)
	if err != nil {
		return nil, err
	}
	now := time.Now().In(from.Location())
	days := eachLocalDay(from, to)
	counts := make([]DayCount, len(days))
	for i, day := range days {
		counts[i] = DayCount{Date: day.Format("2006-01-02"), Value: 0}
	}
	included := make([]SetWindowItem, 0, len(rows))
	for _, set := range rows {
		overlaps := false
		for i, day := range days {
			if !setOverlapsDay(set, day, now) {
				continue
			}
			overlaps = true
			counts[i].Value++
		}
		if !overlaps {
			continue
		}
		done, err := doneTasksInSet(ctx, s.tasks, set)
		if err != nil {
			return nil, err
		}
		included = append(included, SetWindowItem{Set: set, DoneSinceStart: done})
	}
	return &SetWindowStats{Total: len(included), Days: counts, Sets: included}, nil
}

func taskDayCounts(tasks []*ent.Task, from, to time.Time) (int, []DayCount) {
	days := eachLocalDay(from, to)
	counts := make([]DayCount, len(days))
	index := make(map[string]int, len(days))
	for i, day := range days {
		key := day.Format("2006-01-02")
		counts[i] = DayCount{Date: key, Value: 0}
		index[key] = i
	}
	loc := from.Location()
	total := 0
	for _, task := range tasks {
		if task.DoneDateTime == nil {
			continue
		}
		key := task.DoneDateTime.In(loc).Format("2006-01-02")
		slot, ok := index[key]
		if !ok {
			continue
		}
		counts[slot].Value++
		total++
	}
	return total, counts
}

func eachLocalDay(from, to time.Time) []time.Time {
	loc := from.Location()
	cursor := time.Date(from.In(loc).Year(), from.In(loc).Month(), from.In(loc).Day(), 0, 0, 0, 0, loc)
	end := to.In(loc)
	days := make([]time.Time, 0)
	for cursor.Before(end) {
		days = append(days, cursor)
		cursor = cursor.AddDate(0, 0, 1)
	}
	return days
}

func setOverlapsDay(set *ent.TaskSet, dayStart, now time.Time) bool {
	dayEnd := dayStart.AddDate(0, 0, 1)
	if !set.StartedAt.Before(dayEnd) {
		return false
	}
	if set.EndedAt == nil {
		return !dayStart.After(now)
	}
	return !set.EndedAt.Before(dayStart)
}

func doneTasksInSet(ctx context.Context, tasks *TasksRepository, set *ent.TaskSet) (int, error) {
	end := time.Now().UTC()
	if set.EndedAt != nil {
		end = *set.EndedAt
	}
	if !end.After(set.StartedAt) {
		return 0, nil
	}
	return tasks.countDoneTasksInRange(ctx, set.StartedAt, end)
}
