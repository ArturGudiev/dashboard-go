package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// TaskSet is one 25-task batch for a user.
// A row with a null ended_at is the user's open set.
type TaskSet struct {
	ent.Schema
}

func (TaskSet) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").
			Positive().
			Immutable(),
		field.Int("user_id").
			Positive(),
		field.String("name").
			Default("").
			MaxLen(200),
		field.Int("size").
			Default(25).
			Positive(),
		field.Int("baseline_count").
			Default(0).
			NonNegative(),
		field.Int("distraction_count").
			Default(0).
			NonNegative(),
		field.Time("started_at"),
		field.Time("ended_at").
			Optional().
			Nillable(),
	}
}

func (TaskSet) Indexes() []ent.Index {
	return []ent.Index{
		// One open set per user. Closed rows keep ended_at set, so they stay out of this index.
		index.Fields("user_id").
			Unique().
			Annotations(entsql.IndexWhere("ended_at IS NULL")),
	}
}

func (TaskSet) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("task_sets").
			Unique().
			Required().
			Field("user_id"),
		edge.To("states", TaskSetState.Type),
	}
}
