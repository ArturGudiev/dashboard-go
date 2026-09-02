package services

import (
	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/schema"
	"arturgudiev/dashboard/models"
	"arturgudiev/dashboard/repositories"
	"context"
	"errors"
	"sync"
)

type DefinitionsService struct {
	client                   *ent.Client
	containerService         *ContainerService
	definitionsRepository    *repositories.DefinitionsRepository
	childContainerRepository *ChildContainerRepository
}

func NewDefinitionsService(
	client *ent.Client,
	containerService *ContainerService,
	definitionsRepository *repositories.DefinitionsRepository,
	childContainerRepository *ChildContainerRepository,
) *DefinitionsService {
	return &DefinitionsService{
		client:                   client,
		containerService:         containerService,
		definitionsRepository:    definitionsRepository,
		childContainerRepository: childContainerRepository,
	}
}

func (s *DefinitionsService) GetDefinitionFull(ctx context.Context, ID int) (*models.DefinitionFull, error) {
	definition, err := s.definitionsRepository.GetDefinition(ctx, ID)
	if err != nil {
		return nil, err
	}

	subtasks, errSubtasks := s.containerService.GetOpenSubtasksIDs(ctx, schema.ContainerTypeDefinition, ID)
	subproblems, errSubproblems := s.containerService.GetOpenProblemsIDs(ctx, schema.ContainerTypeDefinition, ID)
	subquestions, errSubquestions := s.containerService.GetOpenQuestionsIDs(ctx, schema.ContainerTypeDefinition, ID)
	stories, errStories := s.containerService.GetOpenStoriesIDs(ctx, schema.ContainerTypeDefinition, ID)
	epics, errEpics := s.containerService.GetOpenEpicsIDs(ctx, schema.ContainerTypeDefinition, ID)
	knowledgeNodes, errKnowledgeNodes := s.containerService.GetChildKnowledgeNodesIDs(ctx, schema.ContainerTypeDefinition, ID)
	definitions, errDefinitions := s.containerService.GetChildDefinitionsIDs(ctx, schema.ContainerTypeDefinition, ID)
	knowledgeBits, errKnowledgeBits := s.containerService.GetChildKnowledgeBitsIDs(ctx, schema.ContainerTypeDefinition, ID)
	parentContainers, errParentContainers := s.childContainerRepository.GetParentContainers(ctx, schema.ContainerTypeDefinition, ID)

	if errSubtasks != nil || errParentContainers != nil || errSubproblems != nil || errSubquestions != nil ||
		errStories != nil || errEpics != nil || errKnowledgeNodes != nil || errDefinitions != nil || errKnowledgeBits != nil {
		return nil, errors.New("definition not found")
	}

	return &models.DefinitionFull{
		ID:               ID,
		Name:             definition.Name,
		Value:            definition.Value,
		Tags:             definition.Tags,
		Notes:            definition.Notes,
		Tasks:            subtasks,
		Problems:         subproblems,
		Questions:        subquestions,
		Stories:          stories,
		Epics:            epics,
		Actions:          []int{},
		Definitions:      definitions,
		KnowledgeBits:    knowledgeBits,
		ParentContainers: parentContainers,
		KnowledgeNodes:   knowledgeNodes,
	}, nil
}

func (s *DefinitionsService) GetDefinitionsFull(ctx context.Context, IDs []int) ([]*models.DefinitionFull, error) {
	if len(IDs) == 0 {
		return []*models.DefinitionFull{}, nil
	}

	var wg sync.WaitGroup
	var firstErr error
	var firstErrOnce sync.Once
	byIndex := make([]*models.DefinitionFull, len(IDs))

	for i, id := range IDs {
		wg.Add(1)
		go func(idx int, definitionID int) {
			defer wg.Done()

			definitionFull, err := s.GetDefinitionFull(ctx, definitionID)
			if err != nil {
				firstErrOnce.Do(func() { firstErr = err })
				return
			}
			byIndex[idx] = definitionFull
		}(i, id)
	}

	wg.Wait()

	results := make([]*models.DefinitionFull, 0, len(IDs))
	for _, definitionFull := range byIndex {
		if definitionFull != nil {
			results = append(results, definitionFull)
		}
	}

	if firstErr != nil && len(results) == 0 {
		return nil, firstErr
	}

	return results, firstErr
}

func (s *DefinitionsService) AddDefinition(ctx context.Context, definition models.DefinitionShort, parent *models.ContainerDescription) (*models.DefinitionFull, error) {
	newDefinition, err := s.definitionsRepository.AddDefinition(ctx, definition.Name, definition.Value, definition.Tags, definition.Notes)
	if err != nil {
		return nil, err
	}
	if parent != nil {
		_, err := s.childContainerRepository.AddConnection(ctx, parent.Type, parent.ID, schema.ContainerTypeDefinition, newDefinition.ID)
		if err != nil {
			return nil, err
		}
	}
	return s.GetDefinitionFull(ctx, newDefinition.ID)
}

func (s *DefinitionsService) UpdateDefinition(ctx context.Context, definitionPartial models.DefinitionPartial) (*models.DefinitionFull, error) {
	err := s.definitionsRepository.UpdateDefinition(ctx, definitionPartial)
	if err != nil {
		return nil, err
	}
	return s.GetDefinitionFull(ctx, definitionPartial.ID)
}
