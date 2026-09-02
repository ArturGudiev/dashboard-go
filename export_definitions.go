package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sort"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/alias"
	"arturgudiev/dashboard/ent/containerchild"
	"arturgudiev/dashboard/ent/schema"

	_ "github.com/lib/pq"
)

func openDBClient() (*ent.Client, error) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost/dashboard?sslmode=disable"
	}
	return ent.Open("postgres", dbURL)
}

func exportDefinitions(jsonPath string) error {
	client, err := openDBClient()
	if err != nil {
		return fmt.Errorf("failed opening connection to postgres: %v", err)
	}
	defer client.Close()

	ctx := context.Background()

	if jsonPath == "" {
		jsonPath = "definitions_export.json"
	}

	definitions, err := client.Definition.Query().Order(ent.Asc("id")).All(ctx)
	if err != nil {
		return fmt.Errorf("failed to query definitions: %v", err)
	}

	log.Printf("Exporting %d definitions...", len(definitions))

	export := make([]DefinitionJSON, 0, len(definitions))
	for _, def := range definitions {
		item := DefinitionJSON{
			ID:    def.ID,
			Name:  def.Name,
			Value: def.Value,
			Tags:  def.Tags,
			Notes: def.Notes,
		}

		parents, err := getParentContainersForExport(ctx, client, schema.ContainerTypeDefinition, def.ID)
		if err != nil {
			return err
		}
		item.ParentContainers = parents

		childIDs, err := getChildIDsForExport(ctx, client, schema.ContainerTypeDefinition, def.ID, schema.ContainerTypeTask)
		if err != nil {
			return err
		}
		item.Tasks = childIDs

		childIDs, err = getChildIDsForExport(ctx, client, schema.ContainerTypeDefinition, def.ID, schema.ContainerTypeProblem)
		if err != nil {
			return err
		}
		item.Problems = childIDs

		childIDs, err = getChildIDsForExport(ctx, client, schema.ContainerTypeDefinition, def.ID, schema.ContainerTypeQuestion)
		if err != nil {
			return err
		}
		item.Questions = childIDs

		childIDs, err = getChildIDsForExport(ctx, client, schema.ContainerTypeDefinition, def.ID, schema.ContainerTypeDefinition)
		if err != nil {
			return err
		}
		item.Definitions = childIDs

		childIDs, err = getChildIDsForExport(ctx, client, schema.ContainerTypeDefinition, def.ID, schema.ContainerTypeKnowledgeNode)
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

	log.Printf("Exported %d definitions to %s", len(export), jsonPath)
	return nil
}

func getParentContainersForExport(ctx context.Context, client *ent.Client, childType schema.ContainerType, childID int) ([][]interface{}, error) {
	relations, err := client.ContainerChild.Query().
		Where(
			containerchild.ChildTypeEQ(childType),
			containerchild.ChildID(childID),
		).
		Order(containerchild.ByParentOrder()).
		All(ctx)
	if err != nil {
		return nil, err
	}

	parents := make([][]interface{}, 0, len(relations))
	for _, rel := range relations {
		parents = append(parents, []interface{}{string(rel.ParentType), rel.ParentID})
	}
	return parents, nil
}

func getChildIDsForExport(ctx context.Context, client *ent.Client, parentType schema.ContainerType, parentID int, childType schema.ContainerType) ([]int, error) {
	relations, err := client.ContainerChild.Query().
		Where(
			containerchild.ParentTypeEQ(parentType),
			containerchild.ParentID(parentID),
			containerchild.ChildTypeEQ(childType),
		).
		Order(containerchild.ByChildOrder()).
		All(ctx)
	if err != nil {
		return nil, err
	}

	ids := make([]int, 0, len(relations))
	for _, rel := range relations {
		ids = append(ids, rel.ChildID)
	}
	return ids, nil
}

// exportDefinitionAliases writes definition aliases to a JSON file compatible with import aliases.
func exportDefinitionAliases(jsonPath string) error {
	client, err := openDBClient()
	if err != nil {
		return fmt.Errorf("failed opening connection to postgres: %v", err)
	}
	defer client.Close()

	ctx := context.Background()

	if jsonPath == "" {
		jsonPath = "definition_aliases_export.json"
	}

	aliases, err := client.Alias.Query().
		Where(alias.TypeEQ(schema.AliasTypeDefinition)).
		All(ctx)
	if err != nil {
		return fmt.Errorf("failed to query aliases: %v", err)
	}

	type aliasExport struct {
		Type   string `json:"type"`
		ItemID int    `json:"itemId"`
		Alias  string `json:"alias"`
	}

	export := make([]aliasExport, 0)
	for _, a := range aliases {
		if a.Type != schema.AliasTypeDefinition || a.ItemID == nil {
			continue
		}
		export = append(export, aliasExport{
			Type:   string(a.Type),
			ItemID: *a.ItemID,
			Alias:  a.Alias,
		})
	}

	sort.Slice(export, func(i, j int) bool {
		if export[i].ItemID != export[j].ItemID {
			return export[i].ItemID < export[j].ItemID
		}
		return export[i].Alias < export[j].Alias
	})

	data, err := json.MarshalIndent(export, "", "\t")
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %v", err)
	}

	if err := os.WriteFile(jsonPath, data, 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %v", jsonPath, err)
	}

	log.Printf("Exported %d definition aliases to %s", len(export), jsonPath)
	return nil
}
