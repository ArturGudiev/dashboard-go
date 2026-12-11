package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// StateRecord is one timed work-state session
// (active, processing, tired, overloaded, hard, dont_know).
// A row with a null ended_at is the user's open session.
type StateRecord struct {
	ent.Schema
}

func (StateRecord) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").
			Positive().
			Immutable(),
		field.Int("user_id").
			Positive(),
		field.Enum("kind").
			Values("active", "processing", "tired", "overloaded", "hard", "dont_know"),
		field.Time("started_at"),
		field.Time("paused_at").
			Optional().
			Nillable(),
		field.Int64("accumulated_pause_ms").
			Default(0).
			NonNegative(),
		field.Time("ended_at").
			Optional().
			Nillable(),
		field.Int64("duration_ms").
			Optional().
			Nillable().
			NonNegative(),
	}
}

func (StateRecord) Indexes() []ent.Index {
	return []ent.Index{
		// One open session per user. Closed rows keep ended_at set, so they stay out of this index.
		index.Fields("user_id").
			Unique().
			Annotations(entsql.IndexWhere("ended_at IS NULL")),
	}
}

func (StateRecord) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("state_records").
			Unique().
			Required().
			Field("user_id"),
	}
}
