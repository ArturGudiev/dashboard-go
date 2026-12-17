package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/schema"
	"arturgudiev/dashboard/ent/tasksetstate"
	"arturgudiev/dashboard/models"
	"arturgudiev/dashboard/repositories"
)

const taskSetNameLimit = 200

// ErrTaskSetNameTooLong is returned when a set name is longer than 200 characters.
var ErrTaskSetNameTooLong = errors.New("name is too long")

// ErrInvalidDistractionDelta is returned when a distraction change is not +1 or -1.
var ErrInvalidDistractionDelta = errors.New("delta must be 1 or -1")

// TaskSetDetails is an open or closed set plus the numbers the panel shows.
type TaskSetDetails struct {
	Set            *ent.TaskSet
	DoneSinceStart int
	StateKind      string
}

// TaskSetReport is the task tree and state history for one set.
type TaskSetReport struct {
	Details *TaskSetDetails
	Tree    *models.TaskReportTreeNode
	States  []*ent.TaskSetState
}

type reportLeaf struct {
	Parents []string
	Line    string
}

// TaskSetService starts sets, tracks their states, and builds their reports.
type TaskSetService struct {
	sets       *repositories.TaskSetsRepository
	tasks      *TasksRepository
	containers *ContainerService
}

func NewTaskSetService(
	sets *repositories.TaskSetsRepository,
	tasks *TasksRepository,
	containers *ContainerService,
) *TaskSetService {
	return &TaskSetService{sets: sets, tasks: tasks, containers: containers}
}

// Start snapshots the done-task counter and opens a set of 25.
func (s *TaskSetService) Start(ctx context.Context, userID int, name string, from *time.Time) (*TaskSetDetails, error) {
	name = strings.TrimSpace(name)
	if len([]rune(name)) > taskSetNameLimit {
		return nil, ErrTaskSetNameTooLong
	}
	baseline, err := s.tasks.CountDoneTasks(ctx, from)
	if err != nil {
		return nil, err
	}
	created, err := s.sets.Start(ctx, userID, name, baseline)
	if err != nil {
		return nil, err
	}
	return s.details(ctx, created)
}

func (s *TaskSetService) Current(ctx context.Context, userID int) (*TaskSetDetails, error) {
	set, err := s.sets.Current(ctx, userID)
	if err != nil || set == nil {
		return nil, err
	}
	return s.details(ctx, set)
}

func (s *TaskSetService) Close(ctx context.Context, userID int) (*TaskSetDetails, error) {
	set, err := s.sets.Close(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.details(ctx, set)
}

func (s *TaskSetService) Recent(ctx context.Context, userID int, limit int) ([]*TaskSetDetails, error) {
	rows, err := s.sets.Recent(ctx, userID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]*TaskSetDetails, 0, len(rows))
	for _, row := range rows {
		details, err := s.details(ctx, row)
		if err != nil {
			return nil, err
		}
		out = append(out, details)
	}
	return out, nil
}

// SetState records a mood on the open set. An empty kind clears the current mood.
func (s *TaskSetService) SetState(ctx context.Context, userID int, kind string) (*TaskSetDetails, error) {
	kind = strings.TrimSpace(kind)
	var parsed *tasksetstate.Kind
	if kind != "" {
		value := tasksetstate.Kind(kind)
		if err := tasksetstate.KindValidator(value); err != nil {
			return nil, err
		}
		parsed = &value
	}
	set, err := s.sets.SetState(ctx, userID, parsed)
	if err != nil {
		return nil, err
	}
	return s.details(ctx, set)
}

// AddDistractions changes the open set's distraction count by 1 or -1.
func (s *TaskSetService) AddDistractions(ctx context.Context, userID int, delta int) (*TaskSetDetails, error) {
	if delta != 1 && delta != -1 {
		return nil, ErrInvalidDistractionDelta
	}
	set, err := s.sets.AddDistractions(ctx, userID, delta)
	if err != nil {
		return nil, err
	}
	return s.details(ctx, set)
}

func (s *TaskSetService) Report(ctx context.Context, userID int, id int) (*TaskSetReport, error) {
	set, err := s.sets.GetOwned(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	details, err := s.details(ctx, set)
	if err != nil {
		return nil, err
	}
	end := time.Now().UTC()
	if set.EndedAt != nil {
		end = *set.EndedAt
	}
	var tasks []*ent.Task
	if end.After(set.StartedAt) {
		tasks, err = s.tasks.ListDoneTasksInRange(ctx, set.StartedAt, end)
		if err != nil {
			return nil, err
		}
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
	states, err := s.sets.States(ctx, set.ID)
	if err != nil {
		return nil, err
	}
	var tree *models.TaskReportTreeNode
	if len(leaves) > 0 {
		rootName := set.Name
		if rootName == "" {
			rootName = "Set"
		}
		tree = buildTaskSetReportTree(rootName, leaves)
	}
	return &TaskSetReport{Details: details, Tree: tree, States: states}, nil
}

func (s *TaskSetService) details(ctx context.Context, set *ent.TaskSet) (*TaskSetDetails, error) {
	end := time.Now().UTC()
	if set.EndedAt != nil {
		end = *set.EndedAt
	}
	done := 0
	if end.After(set.StartedAt) {
		count, err := s.tasks.countDoneTasksInRange(ctx, set.StartedAt, end)
		if err != nil {
			return nil, err
		}
		done = count
	}
	kind := ""
	if set.EndedAt == nil {
		state, err := s.sets.OpenState(ctx, set.ID)
		if err != nil {
			return nil, err
		}
		if state != nil {
			kind = string(state.Kind)
		}
	}
	return &TaskSetDetails{Set: set, DoneSinceStart: done, StateKind: kind}, nil
}

func buildTaskSetReportTree(rootName string, leaves []reportLeaf) *models.TaskReportTreeNode {
	root := &models.TaskReportTreeNode{Name: rootName, Depth: 0}
	for _, leaf := range leaves {
		appendElementToReportTree(root, leaf.Parents, leaf.Line)
	}
	return root
}
