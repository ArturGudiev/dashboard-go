package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// WorkLine is one focused timeline session for a task, problem, or question.
// A row with a null ended_at is the user's open line.
type WorkLine struct {
	ent.Schema
}

func (WorkLine) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").
			Positive().
			Immutable(),
		field.Int("user_id").
			Positive(),
		field.Enum("container_type").
			GoType(ContainerType("")),
		field.Int("container_id").
			Positive(),
		field.Time("started_at"),
		field.Time("ended_at").
			Optional().
			Nillable(),
		field.Enum("active_item_type").
			GoType(ContainerType("")).
			Optional().
			Nillable(),
		field.Int("active_item_id").
			Optional().
			Nillable().
			Positive(),
	}
}

func (WorkLine) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id").
			Unique().
			Annotations(entsql.IndexWhere("ended_at IS NULL")),
	}
}

func (WorkLine) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("work_lines").
			Unique().
			Required().
			Field("user_id"),
		edge.To("states", WorkLineState.Type),
		edge.To("storage_items", WorkLineStorageItem.Type),
		edge.To("queue_items", WorkLineQueueItem.Type),
		edge.To("events", WorkLineEvent.Type),
	}
}
