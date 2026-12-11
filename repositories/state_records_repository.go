package repositories

import (
	"context"
	"errors"
	"time"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/staterecord"

	"entgo.io/ent/dialect/sql"
)

// ErrNoOpenStateRecord is returned when pause, resume, or stop is called with no open session.
var ErrNoOpenStateRecord = errors.New("no open state record")

type StateRecordsRepository struct {
	client *ent.Client
}

func NewStateRecordsRepository(client *ent.Client) *StateRecordsRepository {
	return &StateRecordsRepository{client: client}
}

// Current returns the user's open session, or nil when none is running.
func (r *StateRecordsRepository) Current(ctx context.Context, userID int) (*ent.StateRecord, error) {
	record, err := openSession(ctx, r.client.StateRecord, userID)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return record, err
}

// Start closes any open session, then opens a new one.
func (r *StateRecordsRepository) Start(ctx context.Context, userID int, kind staterecord.Kind) (*ent.StateRecord, error) {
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

	now := time.Now().UTC()
	if err := closeOpenSessions(ctx, tx.StateRecord, userID, now); err != nil {
		return nil, err
	}
	created, err := tx.StateRecord.Create().
		SetUserID(userID).
		SetKind(kind).
		SetStartedAt(now).
		SetAccumulatedPauseMs(0).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	committed = true
	return created, nil
}

func (r *StateRecordsRepository) Pause(ctx context.Context, userID int) (*ent.StateRecord, error) {
	record, err := r.open(ctx, userID)
	if err != nil {
		return nil, err
	}
	if record.PausedAt != nil {
		return record, nil
	}
	return r.client.StateRecord.UpdateOneID(record.ID).
		SetPausedAt(time.Now().UTC()).
		Save(ctx)
}

func (r *StateRecordsRepository) Resume(ctx context.Context, userID int) (*ent.StateRecord, error) {
	record, err := r.open(ctx, userID)
	if err != nil {
		return nil, err
	}
	if record.PausedAt == nil {
		return record, nil
	}
	extra := time.Now().UTC().Sub(*record.PausedAt).Milliseconds()
	if extra < 0 {
		extra = 0
	}
	return r.client.StateRecord.UpdateOneID(record.ID).
		SetAccumulatedPauseMs(record.AccumulatedPauseMs + extra).
		ClearPausedAt().
		Save(ctx)
}

func (r *StateRecordsRepository) Stop(ctx context.Context, userID int) (*ent.StateRecord, error) {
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

	now := time.Now().UTC()
	open, err := tx.StateRecord.Query().
		Where(
			staterecord.UserIDEQ(userID),
			staterecord.EndedAtIsNil(),
		).
		Order(staterecord.ByID(sql.OrderDesc())).
		All(ctx)
	if err != nil {
		return nil, err
	}
	if len(open) == 0 {
		return nil, ErrNoOpenStateRecord
	}

	var latest *ent.StateRecord
	for i, record := range open {
		closed, err := closeSession(ctx, tx.StateRecord, record, now)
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

func (r *StateRecordsRepository) open(ctx context.Context, userID int) (*ent.StateRecord, error) {
	record, err := openSession(ctx, r.client.StateRecord, userID)
	if ent.IsNotFound(err) {
		return nil, ErrNoOpenStateRecord
	}
	return record, err
}

func openSession(ctx context.Context, records *ent.StateRecordClient, userID int) (*ent.StateRecord, error) {
	return records.Query().
		Where(
			staterecord.UserIDEQ(userID),
			staterecord.EndedAtIsNil(),
		).
		Order(staterecord.ByID(sql.OrderDesc())).
		First(ctx)
}

func closeOpenSessions(ctx context.Context, records *ent.StateRecordClient, userID int, now time.Time) error {
	open, err := records.Query().
		Where(
			staterecord.UserIDEQ(userID),
			staterecord.EndedAtIsNil(),
		).
		All(ctx)
	if err != nil {
		return err
	}
	for _, record := range open {
		if _, err := closeSession(ctx, records, record, now); err != nil {
			return err
		}
	}
	return nil
}

func closeSession(ctx context.Context, records *ent.StateRecordClient, record *ent.StateRecord, now time.Time) (*ent.StateRecord, error) {
	accumulated, duration := sessionTotals(record, now)
	update := records.UpdateOneID(record.ID).
		SetEndedAt(now).
		SetDurationMs(duration).
		SetAccumulatedPauseMs(accumulated)
	if record.PausedAt != nil {
		update = update.ClearPausedAt()
	}
	return update.Save(ctx)
}

func sessionTotals(record *ent.StateRecord, now time.Time) (accumulated int64, duration int64) {
	accumulated = record.AccumulatedPauseMs
	if record.PausedAt != nil {
		extra := now.Sub(*record.PausedAt).Milliseconds()
		if extra > 0 {
			accumulated += extra
		}
	}
	duration = now.Sub(record.StartedAt).Milliseconds() - accumulated
	if duration < 0 {
		duration = 0
	}
	return accumulated, duration
}
