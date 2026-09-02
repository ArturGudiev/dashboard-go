package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/schema"

	_ "github.com/lib/pq"
)

func exportKnowledgeBits(jsonPath string) error {
	client, err := openDBClient()
	if err != nil {
		return fmt.Errorf("failed opening connection to postgres: %v", err)
	}
	defer client.Close()

	ctx := context.Background()

	if jsonPath == "" {
		jsonPath = "knowledge_bits_export.json"
	}

	knowledgeBits, err := client.KnowledgeBit.Query().Order(ent.Asc("id")).All(ctx)
	if err != nil {
		return fmt.Errorf("failed to query knowledge bits: %v", err)
	}

	log.Printf("Exporting %d knowledge bits...", len(knowledgeBits))

	export := make([]KnowledgeBitJSON, 0, len(knowledgeBits))
	for _, kb := range knowledgeBits {
		item := KnowledgeBitJSON{
			ID:        kb.ID,
			Name:      kb.Name,
			Value:     kb.Value,
			Tags:      kb.Tags,
			Notes:     kb.Notes,
			Extension: kb.Extension,
		}

		parents, err := getParentContainersForExport(ctx, client, schema.ContainerTypeKnowledgeBit, kb.ID)
		if err != nil {
			return err
		}
		item.ParentContainers = parents

		childIDs, err := getChildIDsForExport(ctx, client, schema.ContainerTypeKnowledgeBit, kb.ID, schema.ContainerTypeTask)
		if err != nil {
			return err
		}
		item.Tasks = childIDs

		childIDs, err = getChildIDsForExport(ctx, client, schema.ContainerTypeKnowledgeBit, kb.ID, schema.ContainerTypeProblem)
		if err != nil {
			return err
		}
		item.Problems = childIDs

		childIDs, err = getChildIDsForExport(ctx, client, schema.ContainerTypeKnowledgeBit, kb.ID, schema.ContainerTypeQuestion)
		if err != nil {
			return err
		}
		item.Questions = childIDs

		childIDs, err = getChildIDsForExport(ctx, client, schema.ContainerTypeKnowledgeBit, kb.ID, schema.ContainerTypeDefinition)
		if err != nil {
			return err
		}
		item.Definitions = childIDs

		childIDs, err = getChildIDsForExport(ctx, client, schema.ContainerTypeKnowledgeBit, kb.ID, schema.ContainerTypeKnowledgeBit)
		if err != nil {
			return err
		}
		item.KnowledgeBits = childIDs

		childIDs, err = getChildIDsForExport(ctx, client, schema.ContainerTypeKnowledgeBit, kb.ID, schema.ContainerTypeKnowledgeNode)
		if err != nil {
			return err
		}
		item.KnowledgeNodes = childIDs

		export = append(export, item)
	}

	data, err := json.MarshalIndent(export, "", "\t")
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %v", err)
	}

	if err := os.WriteFile(jsonPath, data, 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %v", jsonPath, err)
	}

	log.Printf("Exported %d knowledge bits to %s", len(export), jsonPath)
	return nil
}
