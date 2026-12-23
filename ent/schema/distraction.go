package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Distraction is one timed interruption, recorded with how long it lasted.
type Distraction struct {
	ent.Schema
}

func (Distraction) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").
			Positive().
			Immutable(),
		field.Time("created_at").
			Default(time.Now).
			Immutable(),
		field.Int64("duration_ms").
			Positive(),
		field.String("description").
			Default("").
			MaxLen(500),
	}
}

func (Distraction) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("created_at"),
	}
}

func (Distraction) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{Table: "distractions"},
	}
}
