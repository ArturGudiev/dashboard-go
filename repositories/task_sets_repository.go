package repositories

import (
	"context"
	"errors"
	"time"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/taskset"
	"arturgudiev/dashboard/ent/tasksetstate"

	"entgo.io/ent/dialect/sql"
)

const TaskSetSize = 25

var (
	// ErrTaskSetAlreadyOpen is returned when starting a set while one is still open.
	ErrTaskSetAlreadyOpen = errors.New("a task set is already open")
	// ErrNoOpenTaskSet is returned when close or state change is called with no open set.
	ErrNoOpenTaskSet = errors.New("no open task set")
)

type TaskSetsRepository struct {
	client *ent.Client
}

func NewTaskSetsRepository(client *ent.Client) *TaskSetsRepository {
	return &TaskSetsRepository{client: client}
}

// Current returns the user's open set, or nil when none is open.
func (r *TaskSetsRepository) Current(ctx context.Context, userID int) (*ent.TaskSet, error) {
	row, err := r.client.TaskSet.Query().
		Where(
			taskset.UserIDEQ(userID),
			taskset.EndedAtIsNil(),
		).
		Order(taskset.ByID(sql.OrderDesc())).
		First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return row, err
}

// Start opens a set. A second open set for the same user is refused.
func (r *TaskSetsRepository) Start(ctx context.Context, userID int, name string, baseline int) (*ent.TaskSet, error) {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	_, err = tx.TaskSet.Query().
		Where(
			taskset.UserIDEQ(userID),
			taskset.EndedAtIsNil(),
		).
		First(ctx)
	if err == nil {
		return nil, ErrTaskSetAlreadyOpen
	}
	if !ent.IsNotFound(err) {
		return nil, err
	}

	created, err := tx.TaskSet.Create().
		SetUserID(userID).
		SetName(name).
		SetSize(TaskSetSize).
		SetBaselineCount(baseline).
		SetStartedAt(time.Now().UTC()).
		Save(ctx)
	if ent.IsConstraintError(err) {
		return nil, ErrTaskSetAlreadyOpen
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	committed = true
	return created, nil
}

// Close ends the open set and any state segment that is still running.
func (r *TaskSetsRepository) Close(ctx context.Context, userID int) (*ent.TaskSet, error) {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	open, err := tx.TaskSet.Query().
		Where(
			taskset.UserIDEQ(userID),
			taskset.EndedAtIsNil(),
		).
		Order(taskset.ByID(sql.OrderDesc())).
		All(ctx)
	if err != nil {
		return nil, err
	}
	if len(open) == 0 {
		return nil, ErrNoOpenTaskSet
	}

	now := time.Now().UTC()
	var latest *ent.TaskSet
	for i, set := range open {
		if err := closeOpenSetStates(ctx, tx, set.ID, now); err != nil {
			return nil, err
		}
		closed, err := tx.TaskSet.UpdateOneID(set.ID).
			SetEndedAt(now).
			Save(ctx)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			latest = closed
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	committed = true
	return latest, nil
}

// Overlapping returns sets that started before to and had not ended before from.
// An open set is included; the caller decides whether it counts on a future day.
func (r *TaskSetsRepository) Overlapping(ctx context.Context, userID int, from, to time.Time) ([]*ent.TaskSet, error) {
	return r.client.TaskSet.Query().
		Where(
			taskset.UserIDEQ(userID),
			taskset.StartedAtLT(to),
			taskset.Or(
				taskset.EndedAtIsNil(),
				taskset.EndedAtGTE(from),
			),
		).
		Order(taskset.ByStartedAt()).
		All(ctx)
}

// Recent returns closed sets, newest first.
func (r *TaskSetsRepository) Recent(ctx context.Context, userID int, limit int) ([]*ent.TaskSet, error) {
	if limit <= 0 || limit > 20 {
		limit = 10
	}
	return r.client.TaskSet.Query().
		Where(
			taskset.UserIDEQ(userID),
			taskset.EndedAtNotNil(),
		).
		Order(taskset.ByEndedAt(sql.OrderDesc())).
		Limit(limit).
		All(ctx)
}

// GetOwned returns the set when it belongs to the user.
func (r *TaskSetsRepository) GetOwned(ctx context.Context, userID int, id int) (*ent.TaskSet, error) {
	return r.client.TaskSet.Query().
		Where(
			taskset.IDEQ(id),
			taskset.UserIDEQ(userID),
		).
		Only(ctx)
}

// States returns every state segment of a set, oldest first.
func (r *TaskSetsRepository) States(ctx context.Context, setID int) ([]*ent.TaskSetState, error) {
	return r.client.TaskSetState.Query().
		Where(tasksetstate.TaskSetIDEQ(setID)).
		Order(tasksetstate.ByStartedAt()).
		All(ctx)
}

// OpenState returns the set's current state segment, or nil when the set has no state.
func (r *TaskSetsRepository) OpenState(ctx context.Context, setID int) (*ent.TaskSetState, error) {
	row, err := r.client.TaskSetState.Query().
		Where(
			tasksetstate.TaskSetIDEQ(setID),
			tasksetstate.EndedAtIsNil(),
		).
		First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return row, err
}

// SetState ends the current segment and starts kind. A nil kind only ends the current segment.
func (r *TaskSetsRepository) SetState(ctx context.Context, userID int, kind *tasksetstate.Kind) (*ent.TaskSet, error) {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	set, err := tx.TaskSet.Query().
		Where(
			taskset.UserIDEQ(userID),
			taskset.EndedAtIsNil(),
		).
		Order(taskset.ByID(sql.OrderDesc())).
		First(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrNoOpenTaskSet
	}
	if err != nil {
		return nil, err
	}

	openStates, err := tx.TaskSetState.Query().
		Where(
			tasksetstate.TaskSetIDEQ(set.ID),
			tasksetstate.EndedAtIsNil(),
		).
		All(ctx)
	if err != nil {
		return nil, err
	}

	if kind != nil && len(openStates) == 1 && openStates[0].Kind == *kind {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		committed = true
		return set, nil
	}

	now := time.Now().UTC()
	if err := closeSetStates(ctx, tx, openStates, now); err != nil {
		return nil, err
	}
	if kind != nil {
		if _, err := tx.TaskSetState.Create().
			SetTaskSetID(set.ID).
			SetKind(*kind).
			SetStartedAt(now).
			Save(ctx); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	committed = true
	return set, nil
}

// AddDistractions changes the open set's distraction count by delta.
// The count never goes below zero.
func (r *TaskSetsRepository) AddDistractions(ctx context.Context, userID int, delta int) (*ent.TaskSet, error) {
	set, err := r.client.TaskSet.Query().
		Where(
			taskset.UserIDEQ(userID),
			taskset.EndedAtIsNil(),
		).
		Order(taskset.ByID(sql.OrderDesc())).
		First(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrNoOpenTaskSet
	}
	if err != nil {
		return nil, err
	}
	next := set.DistractionCount + delta
	if next < 0 {
		next = 0
	}
	if next == set.DistractionCount {
		return set, nil
	}
	return r.client.TaskSet.UpdateOneID(set.ID).
		SetDistractionCount(next).
		Save(ctx)
}

func closeOpenSetStates(ctx context.Context, tx *ent.Tx, setID int, now time.Time) error {
	openStates, err := tx.TaskSetState.Query().
		Where(
			tasksetstate.TaskSetIDEQ(setID),
			tasksetstate.EndedAtIsNil(),
		).
		All(ctx)
	if err != nil {
		return err
	}
	return closeSetStates(ctx, tx, openStates, now)
}

func closeSetStates(ctx context.Context, tx *ent.Tx, states []*ent.TaskSetState, now time.Time) error {
	for _, state := range states {
		if _, err := tx.TaskSetState.UpdateOneID(state.ID).
			SetEndedAt(now).
			Save(ctx); err != nil {
			return err
		}
	}
	return nil
}
