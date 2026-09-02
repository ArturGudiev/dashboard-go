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

type KnowledgeBitsService struct {
	client                   *ent.Client
	containerService         *ContainerService
	knowledgeBitsRepository  *repositories.KnowledgeBitsRepository
	childContainerRepository *ChildContainerRepository
}

func NewKnowledgeBitsService(
	client *ent.Client,
	containerService *ContainerService,
	knowledgeBitsRepository *repositories.KnowledgeBitsRepository,
	childContainerRepository *ChildContainerRepository,
) *KnowledgeBitsService {
	return &KnowledgeBitsService{
		client:                   client,
		containerService:         containerService,
		knowledgeBitsRepository:  knowledgeBitsRepository,
		childContainerRepository: childContainerRepository,
	}
}

func (s *KnowledgeBitsService) GetKnowledgeBitFull(ctx context.Context, ID int) (*models.KnowledgeBitFull, error) {
	knowledgeBit, err := s.knowledgeBitsRepository.GetKnowledgeBit(ctx, ID)
	if err != nil {
		return nil, err
	}

	subtasks, errSubtasks := s.containerService.GetOpenSubtasksIDs(ctx, schema.ContainerTypeKnowledgeBit, ID)
	subproblems, errSubproblems := s.containerService.GetOpenProblemsIDs(ctx, schema.ContainerTypeKnowledgeBit, ID)
	subquestions, errSubquestions := s.containerService.GetOpenQuestionsIDs(ctx, schema.ContainerTypeKnowledgeBit, ID)
	stories, errStories := s.containerService.GetOpenStoriesIDs(ctx, schema.ContainerTypeKnowledgeBit, ID)
	epics, errEpics := s.containerService.GetOpenEpicsIDs(ctx, schema.ContainerTypeKnowledgeBit, ID)
	knowledgeNodes, errKnowledgeNodes := s.containerService.GetChildKnowledgeNodesIDs(ctx, schema.ContainerTypeKnowledgeBit, ID)
	definitions, errDefinitions := s.containerService.GetChildDefinitionsIDs(ctx, schema.ContainerTypeKnowledgeBit, ID)
	knowledgeBits, errKnowledgeBits := s.containerService.GetChildKnowledgeBitsIDs(ctx, schema.ContainerTypeKnowledgeBit, ID)
	parentContainers, errParentContainers := s.childContainerRepository.GetParentContainers(ctx, schema.ContainerTypeKnowledgeBit, ID)

	if errSubtasks != nil || errParentContainers != nil || errSubproblems != nil || errSubquestions != nil ||
		errStories != nil || errEpics != nil || errKnowledgeNodes != nil || errDefinitions != nil || errKnowledgeBits != nil {
		return nil, errors.New("knowledge bit not found")
	}

	return &models.KnowledgeBitFull{
		ID:               ID,
		Name:             knowledgeBit.Name,
		Value:            knowledgeBit.Value,
		Tags:             knowledgeBit.Tags,
		Notes:            knowledgeBit.Notes,
		Extension:        knowledgeBit.Extension,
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

func (s *KnowledgeBitsService) GetKnowledgeBitsFull(ctx context.Context, IDs []int) ([]*models.KnowledgeBitFull, error) {
	if len(IDs) == 0 {
		return []*models.KnowledgeBitFull{}, nil
	}

	var wg sync.WaitGroup
	var firstErr error
	var firstErrOnce sync.Once
	byIndex := make([]*models.KnowledgeBitFull, len(IDs))

	for i, id := range IDs {
		wg.Add(1)
		go func(idx int, knowledgeBitID int) {
			defer wg.Done()

			knowledgeBitFull, err := s.GetKnowledgeBitFull(ctx, knowledgeBitID)
			if err != nil {
				firstErrOnce.Do(func() { firstErr = err })
				return
			}
			byIndex[idx] = knowledgeBitFull
		}(i, id)
	}

	wg.Wait()

	results := make([]*models.KnowledgeBitFull, 0, len(IDs))
	for _, knowledgeBitFull := range byIndex {
		if knowledgeBitFull != nil {
			results = append(results, knowledgeBitFull)
		}
	}

	if firstErr != nil && len(results) == 0 {
		return nil, firstErr
	}

	return results, firstErr
}

func (s *KnowledgeBitsService) AddKnowledgeBit(ctx context.Context, knowledgeBit models.KnowledgeBitShort, parent *models.ContainerDescription) (*models.KnowledgeBitFull, error) {
	newKnowledgeBit, err := s.knowledgeBitsRepository.AddKnowledgeBit(ctx, knowledgeBit.Name, knowledgeBit.Value, knowledgeBit.Tags, knowledgeBit.Notes, knowledgeBit.Extension)
	if err != nil {
		return nil, err
	}
	if parent != nil {
		_, err := s.childContainerRepository.AddConnection(ctx, parent.Type, parent.ID, schema.ContainerTypeKnowledgeBit, newKnowledgeBit.ID)
		if err != nil {
			return nil, err
		}
	}
	return s.GetKnowledgeBitFull(ctx, newKnowledgeBit.ID)
}

func (s *KnowledgeBitsService) UpdateKnowledgeBit(ctx context.Context, knowledgeBitPartial models.KnowledgeBitPartial) (*models.KnowledgeBitFull, error) {
	err := s.knowledgeBitsRepository.UpdateKnowledgeBit(ctx, knowledgeBitPartial)
	if err != nil {
		return nil, err
	}
	return s.GetKnowledgeBitFull(ctx, knowledgeBitPartial.ID)
}
