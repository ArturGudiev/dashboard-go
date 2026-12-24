package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// WorkLineStorageItem is a container child held on a line until it is placed.
type WorkLineStorageItem struct {
	ent.Schema
}

func (WorkLineStorageItem) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").
			Positive().
			Immutable(),
		field.Int("work_line_id").
			Positive(),
		field.Enum("item_type").
			GoType(ContainerType("")),
		field.Int("item_id").
			Positive(),
		field.Time("added_at"),
		field.Time("placed_at").
			Optional().
			Nillable(),
	}
}

func (WorkLineStorageItem) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("work_line_id", "item_type", "item_id").
			Unique(),
	}
}

func (WorkLineStorageItem) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("work_line", WorkLine.Type).
			Ref("storage_items").
			Unique().
			Required().
			Field("work_line_id"),
	}
}
