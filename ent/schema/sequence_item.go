package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// SequenceItem is one entry in a global or container-owned stack or queue.
// Membership is not a parent-child link: the same task can stay under an epic
// and also sit in the global stack.
type SequenceItem struct {
	ent.Schema
}

func (SequenceItem) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").
			Positive().
			Immutable(),
		field.Enum("kind").
			Values("stack", "queue"),
		// owner_type is "global" or a holding container. It is not ContainerType,
		// because "global" is not a container.
		field.Enum("owner_type").
			Values("global", "epic", "story", "task"),
		// owner_id is 0 for the global stack and the global queue.
		field.Int("owner_id").
			Default(0).
			NonNegative(),
		field.Enum("item_type").
			Values("task", "problem", "question"),
		field.Int("item_id").
			Positive(),
		field.Int("position").
			Default(0).
			NonNegative(),
	}
}

func (SequenceItem) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("kind", "owner_type", "owner_id", "item_type", "item_id").
			Unique(),
		index.Fields("kind", "owner_type", "owner_id", "position"),
	}
}

func (SequenceItem) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{Table: "sequence_items"},
	}
}
