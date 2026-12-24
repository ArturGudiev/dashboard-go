package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// WorkLineEvent is one marker or span on a work line.
type WorkLineEvent struct {
	ent.Schema
}

func (WorkLineEvent) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").
			Positive().
			Immutable(),
		field.Int("work_line_id").
			Positive(),
		field.Enum("kind").
			Values("item_started", "item_done", "subtask_started", "subtask_done", "distraction"),
		field.Time("occurred_at"),
		field.Time("ended_at").
			Optional().
			Nillable(),
		field.Enum("item_type").
			GoType(ContainerType("")).
			Optional().
			Nillable(),
		field.Int("item_id").
			Optional().
			Nillable().
			Positive(),
		field.Int("parent_event_id").
			Optional().
			Nillable().
			Positive(),
		field.Int("distraction_id").
			Optional().
			Nillable().
			Positive(),
		field.String("description").
			Default(""),
		field.Int64("duration_ms").
			Optional().
			Nillable().
			NonNegative(),
	}
}

func (WorkLineEvent) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("work_line_id", "occurred_at"),
	}
}

func (WorkLineEvent) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("work_line", WorkLine.Type).
			Ref("events").
			Unique().
			Required().
			Field("work_line_id"),
	}
}
