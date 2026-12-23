package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/distraction"
)

const (
	maxDistractionDuration    = 24 * time.Hour
	maxDistractionDescription = 500
)

var ErrDistractionInvalid = errors.New("invalid distraction request")

// DistractionView is one recorded distraction.
type DistractionView struct {
	ID          int       `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	DurationMs  int64     `json:"duration_ms"`
	Description string    `json:"description"`
}

// DistractionWindow is the distractions in [from, to), plus totals.
type DistractionWindow struct {
	Items           []DistractionView `json:"items"`
	Total           int               `json:"total"`
	TotalDurationMs int64             `json:"total_duration_ms"`
}

// DistractionService records distractions and lists them for a time window.
type DistractionService struct {
	client *ent.Client
}

func NewDistractionService(client *ent.Client) *DistractionService {
	return &DistractionService{client: client}
}

func (s *DistractionService) Add(ctx context.Context, durationMs int64, description string) (*DistractionView, error) {
	if err := validateDistractionDuration(durationMs); err != nil {
		return nil, err
	}
	description, err := normalizeDistractionDescription(description)
	if err != nil {
		return nil, err
	}
	row, err := s.client.Distraction.Create().
		SetDurationMs(durationMs).
		SetDescription(description).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	view := distractionView(row)
	return &view, nil
}

func (s *DistractionService) List(ctx context.Context, from, to time.Time) (*DistractionWindow, error) {
	if !to.After(from) {
		return nil, fmt.Errorf("%w: to must be after from", ErrDistractionInvalid)
	}
	rows, err := s.client.Distraction.Query().
		Where(
			distraction.CreatedAtGTE(from),
			distraction.CreatedAtLT(to),
		).
		Order(distraction.ByCreatedAt(sql.OrderAsc()), distraction.ByID(sql.OrderAsc())).
		All(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]DistractionView, 0, len(rows))
	var totalDuration int64
	for _, row := range rows {
		items = append(items, distractionView(row))
		totalDuration += row.DurationMs
	}
	return &DistractionWindow{
		Items:           items,
		Total:           len(items),
		TotalDurationMs: totalDuration,
	}, nil
}

func normalizeDistractionDescription(description string) (string, error) {
	description = strings.TrimSpace(description)
	if len(description) > maxDistractionDescription {
		return "", fmt.Errorf("%w: description cannot be longer than %d characters", ErrDistractionInvalid, maxDistractionDescription)
	}
	return description, nil
}

func validateDistractionDuration(durationMs int64) error {
	if durationMs <= 0 {
		return fmt.Errorf("%w: duration must be greater than zero", ErrDistractionInvalid)
	}
	if durationMs > maxDistractionDuration.Milliseconds() {
		return fmt.Errorf("%w: duration cannot be longer than 24 hours", ErrDistractionInvalid)
	}
	return nil
}

func distractionView(row *ent.Distraction) DistractionView {
	return DistractionView{
		ID:          row.ID,
		CreatedAt:   row.CreatedAt,
		DurationMs:  row.DurationMs,
		Description: row.Description,
	}
}
