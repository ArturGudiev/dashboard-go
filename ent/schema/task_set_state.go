package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// TaskSetState is one stretch of an optional mood on a task set.
// A row with a null ended_at is the set's current state.
type TaskSetState struct {
	ent.Schema
}

func (TaskSetState) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").
			Positive().
			Immutable(),
		field.Int("task_set_id").
			Positive(),
		field.Enum("kind").
			Values("active", "planning", "dont_know", "overwhelmed", "emptiness"),
		field.Time("started_at"),
		field.Time("ended_at").
			Optional().
			Nillable(),
	}
}

func (TaskSetState) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("task_set_id").
			Unique().
			Annotations(entsql.IndexWhere("ended_at IS NULL")),
	}
}

func (TaskSetState) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("task_set", TaskSet.Type).
			Ref("states").
			Unique().
			Required().
			Field("task_set_id"),
	}
}
