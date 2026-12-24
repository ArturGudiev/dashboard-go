package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// WorkLineState is one stretch of mood on a work line.
// A row with a null ended_at is the line's current state.
type WorkLineState struct {
	ent.Schema
}

func (WorkLineState) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").
			Positive().
			Immutable(),
		field.Int("work_line_id").
			Positive(),
		field.Enum("kind").
			Values("active", "thinking", "planning", "dont_know"),
		field.Time("started_at"),
		field.Time("ended_at").
			Optional().
			Nillable(),
	}
}

func (WorkLineState) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("work_line_id").
			Unique().
			Annotations(entsql.IndexWhere("ended_at IS NULL")),
	}
}

func (WorkLineState) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("work_line", WorkLine.Type).
			Ref("states").
			Unique().
			Required().
			Field("work_line_id"),
	}
}
