package repositories

import (
	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/models"
	"context"
)

type KnowledgeBitsRepository struct {
	client *ent.Client
}

func NewKnowledgeBitsRepository(client *ent.Client) *KnowledgeBitsRepository {
	return &KnowledgeBitsRepository{client: client}
}

func (r *KnowledgeBitsRepository) GetKnowledgeBit(ctx context.Context, ID int) (*ent.KnowledgeBit, error) {
	return r.client.KnowledgeBit.Get(ctx, ID)
}

func (r *KnowledgeBitsRepository) AddKnowledgeBit(ctx context.Context, name, value string, tags []string, notes, extension string) (*ent.KnowledgeBit, error) {
	return r.client.KnowledgeBit.Create().
		SetName(name).
		SetValue(value).
		SetTags(tags).
		SetNotes(notes).
		SetExtension(extension).
		Save(ctx)
}

func (r *KnowledgeBitsRepository) UpdateKnowledgeBit(ctx context.Context, knowledgeBit models.KnowledgeBitPartial) error {
	updateBuilder := r.client.KnowledgeBit.UpdateOneID(knowledgeBit.ID)

	if knowledgeBit.Name != nil {
		updateBuilder = updateBuilder.SetName(*knowledgeBit.Name)
	}
	if knowledgeBit.Value != nil {
		updateBuilder = updateBuilder.SetValue(*knowledgeBit.Value)
	}
	if knowledgeBit.Notes != nil {
		updateBuilder = updateBuilder.SetNotes(*knowledgeBit.Notes)
	}
	if knowledgeBit.Tags != nil {
		updateBuilder = updateBuilder.SetTags(*knowledgeBit.Tags)
	}
	if knowledgeBit.Extension != nil {
		updateBuilder = updateBuilder.SetExtension(*knowledgeBit.Extension)
	}

	_, err := updateBuilder.Save(ctx)
	return err
}
