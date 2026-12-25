package repositories

import (
	"context"
	"errors"
	"time"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/schema"
	"arturgudiev/dashboard/ent/workline"
	"arturgudiev/dashboard/ent/worklineevent"
	"arturgudiev/dashboard/ent/worklinequeueitem"
	"arturgudiev/dashboard/ent/worklinestate"
	"arturgudiev/dashboard/ent/worklinestorageitem"

	"entgo.io/ent/dialect/sql"
)

var (
	// ErrWorkLineAlreadyOpen is returned when starting a line while one is still open.
	ErrWorkLineAlreadyOpen = errors.New("a work line is already open")
	// ErrNoOpenWorkLine is returned when an action needs an open line.
	ErrNoOpenWorkLine = errors.New("no open work line")
	// ErrWorkLineStorageDuplicate is returned when the same item is added twice.
	ErrWorkLineStorageDuplicate = errors.New("item is already in line storage")
	// ErrWorkLineStorageMissing is returned when a storage item is not on the line.
	ErrWorkLineStorageMissing = errors.New("item is not in line storage")
	// ErrWorkLineQueueMissing is returned when a queue task is not on the line.
	ErrWorkLineQueueMissing = errors.New("task is not in the line task list")
)

type WorkLineStorageRef struct {
	Type schema.ContainerType
	ID   int
}

type WorkLinesRepository struct {
	client *ent.Client
}

func NewWorkLinesRepository(client *ent.Client) *WorkLinesRepository {
	return &WorkLinesRepository{client: client}
}

func (r *WorkLinesRepository) Current(ctx context.Context, userID int) (*ent.WorkLine, error) {
	row, err := r.client.WorkLine.Query().
		Where(
			workline.UserIDEQ(userID),
			workline.EndedAtIsNil(),
		).
		Order(workline.ByID(sql.OrderDesc())).
		First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return row, err
}

func (r *WorkLinesRepository) Start(ctx context.Context, userID int, containerType schema.ContainerType, containerID int) (*ent.WorkLine, error) {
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

	_, err = tx.WorkLine.Query().
		Where(
			workline.UserIDEQ(userID),
			workline.EndedAtIsNil(),
		).
		First(ctx)
	if err == nil {
		return nil, ErrWorkLineAlreadyOpen
	}
	if !ent.IsNotFound(err) {
		return nil, err
	}

	created, err := tx.WorkLine.Create().
		SetUserID(userID).
		SetContainerType(containerType).
		SetContainerID(containerID).
		SetStartedAt(time.Now().UTC()).
		Save(ctx)
	if ent.IsConstraintError(err) {
		return nil, ErrWorkLineAlreadyOpen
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

func (r *WorkLinesRepository) Close(ctx context.Context, userID int) (*ent.WorkLine, error) {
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

	open, err := tx.WorkLine.Query().
		Where(
			workline.UserIDEQ(userID),
			workline.EndedAtIsNil(),
		).
		Order(workline.ByID(sql.OrderDesc())).
		All(ctx)
	if err != nil {
		return nil, err
	}
	if len(open) == 0 {
		return nil, ErrNoOpenWorkLine
	}

	now := time.Now().UTC()
	var latest *ent.WorkLine
	for i, line := range open {
		if err := closeOpenLineStates(ctx, tx, line.ID, now); err != nil {
			return nil, err
		}
		closed, err := tx.WorkLine.UpdateOneID(line.ID).
			SetEndedAt(now).
			ClearActiveItemType().
			ClearActiveItemID().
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

func (r *WorkLinesRepository) GetOwned(ctx context.Context, userID int, id int) (*ent.WorkLine, error) {
	return r.client.WorkLine.Query().
		Where(
			workline.IDEQ(id),
			workline.UserIDEQ(userID),
		).
		Only(ctx)
}

func (r *WorkLinesRepository) States(ctx context.Context, lineID int) ([]*ent.WorkLineState, error) {
	return r.client.WorkLineState.Query().
		Where(worklinestate.WorkLineIDEQ(lineID)).
		Order(worklinestate.ByStartedAt()).
		All(ctx)
}

func (r *WorkLinesRepository) OpenState(ctx context.Context, lineID int) (*ent.WorkLineState, error) {
	row, err := r.client.WorkLineState.Query().
		Where(
			worklinestate.WorkLineIDEQ(lineID),
			worklinestate.EndedAtIsNil(),
		).
		First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return row, err
}

func (r *WorkLinesRepository) SetState(ctx context.Context, userID int, kind *worklinestate.Kind) (*ent.WorkLine, error) {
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

	line, err := tx.WorkLine.Query().
		Where(
			workline.UserIDEQ(userID),
			workline.EndedAtIsNil(),
		).
		Order(workline.ByID(sql.OrderDesc())).
		First(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrNoOpenWorkLine
	}
	if err != nil {
		return nil, err
	}

	openStates, err := tx.WorkLineState.Query().
		Where(
			worklinestate.WorkLineIDEQ(line.ID),
			worklinestate.EndedAtIsNil(),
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
		return line, nil
	}

	now := time.Now().UTC()
	if err := closeLineStates(ctx, tx, openStates, now); err != nil {
		return nil, err
	}
	if kind != nil {
		if _, err := tx.WorkLineState.Create().
			SetWorkLineID(line.ID).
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
	return line, nil
}

func (r *WorkLinesRepository) StorageItems(ctx context.Context, lineID int) ([]*ent.WorkLineStorageItem, error) {
	return r.client.WorkLineStorageItem.Query().
		Where(worklinestorageitem.WorkLineIDEQ(lineID)).
		Order(worklinestorageitem.ByAddedAt(), worklinestorageitem.ByID()).
		All(ctx)
}

func (r *WorkLinesRepository) AddStorageItem(ctx context.Context, lineID int, itemType schema.ContainerType, itemID int) (*ent.WorkLineStorageItem, error) {
	created, err := r.client.WorkLineStorageItem.Create().
		SetWorkLineID(lineID).
		SetItemType(itemType).
		SetItemID(itemID).
		SetAddedAt(time.Now().UTC()).
		Save(ctx)
	if ent.IsConstraintError(err) {
		return nil, ErrWorkLineStorageDuplicate
	}
	return created, err
}

func (r *WorkLinesRepository) StorageItem(ctx context.Context, lineID int, itemType schema.ContainerType, itemID int) (*ent.WorkLineStorageItem, error) {
	row, err := r.client.WorkLineStorageItem.Query().
		Where(
			worklinestorageitem.WorkLineIDEQ(lineID),
			worklinestorageitem.ItemTypeEQ(itemType),
			worklinestorageitem.ItemIDEQ(itemID),
		).
		Only(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrWorkLineStorageMissing
	}
	return row, err
}

func (r *WorkLinesRepository) MarkStoragePlaced(ctx context.Context, id int) (*ent.WorkLineStorageItem, error) {
	return r.client.WorkLineStorageItem.UpdateOneID(id).
		SetPlacedAt(time.Now().UTC()).
		Save(ctx)
}

func (r *WorkLinesRepository) QueueItems(ctx context.Context, lineID int) ([]*ent.WorkLineQueueItem, error) {
	return r.client.WorkLineQueueItem.Query().
		Where(worklinequeueitem.WorkLineIDEQ(lineID)).
		Order(worklinequeueitem.ByAddedAt(), worklinequeueitem.ByID()).
		All(ctx)
}

func (r *WorkLinesRepository) AddQueueItem(ctx context.Context, lineID int, taskID int) (*ent.WorkLineQueueItem, error) {
	return r.client.WorkLineQueueItem.Create().
		SetWorkLineID(lineID).
		SetTaskID(taskID).
		SetAddedAt(time.Now().UTC()).
		Save(ctx)
}

func (r *WorkLinesRepository) QueueItem(ctx context.Context, lineID int, queueID int) (*ent.WorkLineQueueItem, error) {
	row, err := r.client.WorkLineQueueItem.Query().
		Where(
			worklinequeueitem.IDEQ(queueID),
			worklinequeueitem.WorkLineIDEQ(lineID),
		).
		Only(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrWorkLineQueueMissing
	}
	return row, err
}

func (r *WorkLinesRepository) DeleteQueueItem(ctx context.Context, id int) error {
	return r.client.WorkLineQueueItem.DeleteOneID(id).Exec(ctx)
}

func (r *WorkLinesRepository) Events(ctx context.Context, lineID int) ([]*ent.WorkLineEvent, error) {
	return r.client.WorkLineEvent.Query().
		Where(worklineevent.WorkLineIDEQ(lineID)).
		Order(worklineevent.ByOccurredAt(), worklineevent.ByID()).
		All(ctx)
}

type WorkLineEventInput struct {
	Kind          worklineevent.Kind
	OccurredAt    time.Time
	EndedAt       *time.Time
	ItemType      *schema.ContainerType
	ItemID        *int
	ParentEventID *int
	DistractionID *int
	Description   string
	DurationMs    *int64
}

func (r *WorkLinesRepository) AddEvent(ctx context.Context, lineID int, input WorkLineEventInput) (*ent.WorkLineEvent, error) {
	create := r.client.WorkLineEvent.Create().
		SetWorkLineID(lineID).
		SetKind(input.Kind).
		SetOccurredAt(input.OccurredAt).
		SetDescription(input.Description)
	if input.EndedAt != nil {
		create.SetEndedAt(*input.EndedAt)
	}
	if input.ItemType != nil {
		create.SetItemType(*input.ItemType)
	}
	if input.ItemID != nil {
		create.SetItemID(*input.ItemID)
	}
	if input.ParentEventID != nil {
		create.SetParentEventID(*input.ParentEventID)
	}
	if input.DistractionID != nil {
		create.SetDistractionID(*input.DistractionID)
	}
	if input.DurationMs != nil {
		create.SetDurationMs(*input.DurationMs)
	}
	return create.Save(ctx)
}

func (r *WorkLinesRepository) LatestStartEvent(ctx context.Context, lineID int, itemType schema.ContainerType, itemID int) (*ent.WorkLineEvent, error) {
	row, err := r.client.WorkLineEvent.Query().
		Where(
			worklineevent.WorkLineIDEQ(lineID),
			worklineevent.KindIn(worklineevent.KindItemStarted, worklineevent.KindSubtaskStarted),
			worklineevent.ItemTypeEQ(itemType),
			worklineevent.ItemIDEQ(itemID),
		).
		Order(worklineevent.ByOccurredAt(sql.OrderDesc()), worklineevent.ByID(sql.OrderDesc())).
		First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return row, err
}

func (r *WorkLinesRepository) SetActive(ctx context.Context, lineID int, itemType schema.ContainerType, itemID int) (*ent.WorkLine, error) {
	return r.client.WorkLine.UpdateOneID(lineID).
		SetActiveItemType(itemType).
		SetActiveItemID(itemID).
		Save(ctx)
}

func (r *WorkLinesRepository) ClearActive(ctx context.Context, lineID int) (*ent.WorkLine, error) {
	return r.client.WorkLine.UpdateOneID(lineID).
		ClearActiveItemType().
		ClearActiveItemID().
		Save(ctx)
}

func closeOpenLineStates(ctx context.Context, tx *ent.Tx, lineID int, now time.Time) error {
	openStates, err := tx.WorkLineState.Query().
		Where(
			worklinestate.WorkLineIDEQ(lineID),
			worklinestate.EndedAtIsNil(),
		).
		All(ctx)
	if err != nil {
		return err
	}
	return closeLineStates(ctx, tx, openStates, now)
}

func closeLineStates(ctx context.Context, tx *ent.Tx, states []*ent.WorkLineState, now time.Time) error {
	for _, state := range states {
		if _, err := tx.WorkLineState.UpdateOneID(state.ID).
			SetEndedAt(now).
			Save(ctx); err != nil {
			return err
		}
	}
	return nil
}
