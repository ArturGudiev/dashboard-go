package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// WorkLineQueueItem is a task held on a line until it is finished or started.
type WorkLineQueueItem struct {
	ent.Schema
}

func (WorkLineQueueItem) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").
			Positive().
			Immutable(),
		field.Int("work_line_id").
			Positive(),
		field.Int("task_id").
			Positive(),
		field.Time("added_at"),
	}
}

func (WorkLineQueueItem) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("work_line_id", "task_id").
			Unique(),
		index.Fields("work_line_id", "added_at"),
	}
}

func (WorkLineQueueItem) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("work_line", WorkLine.Type).
			Ref("queue_items").
			Unique().
			Required().
			Field("work_line_id"),
	}
}
