package repositories

import (
	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/models"
	"context"
)

type DefinitionsRepository struct {
	client *ent.Client
}

func NewDefinitionsRepository(client *ent.Client) *DefinitionsRepository {
	return &DefinitionsRepository{client: client}
}

func (r *DefinitionsRepository) GetDefinition(ctx context.Context, ID int) (*ent.Definition, error) {
	return r.client.Definition.Get(ctx, ID)
}

func (r *DefinitionsRepository) AddDefinition(ctx context.Context, name, value string, tags []string, notes string) (*ent.Definition, error) {
	return r.client.Definition.Create().
		SetName(name).
		SetValue(value).
		SetTags(tags).
		SetNotes(notes).
		Save(ctx)
}

func (r *DefinitionsRepository) UpdateDefinition(ctx context.Context, definition models.DefinitionPartial) error {
	updateBuilder := r.client.Definition.UpdateOneID(definition.ID)

	if definition.Name != nil {
		updateBuilder = updateBuilder.SetName(*definition.Name)
	}
	if definition.Value != nil {
		updateBuilder = updateBuilder.SetValue(*definition.Value)
	}
	if definition.Notes != nil {
		updateBuilder = updateBuilder.SetNotes(*definition.Notes)
	}
	if definition.Tags != nil {
		updateBuilder = updateBuilder.SetTags(*definition.Tags)
	}

	_, err := updateBuilder.Save(ctx)
	return err
}
