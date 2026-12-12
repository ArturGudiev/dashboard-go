package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// InboxItem is a temporary capture. It is not a task, question, or problem
// until it is moved into an epic, story, or task.
type InboxItem struct {
	ent.Schema
}

func (InboxItem) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").
			Positive().
			Immutable(),
		field.Enum("item_type").
			Values("task", "question", "problem"),
		field.String("description").
			NotEmpty(),
		field.Time("created_at").
			Default(time.Now).
			Immutable(),
	}
}

func (InboxItem) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{Table: "inbox_items"},
	}
}
