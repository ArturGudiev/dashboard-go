package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

type Definition struct {
	ent.Schema
}

func (Definition) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").
			Positive().
			Immutable(),
		field.String("name").
			NotEmpty(),
		field.String("value").
			Default(""),
		field.Strings("tags").
			Default([]string{}),
		field.String("notes").
			Default(""),
	}
}
