package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/containerchild"
	"arturgudiev/dashboard/ent/schema"
	"arturgudiev/dashboard/ent/worklineevent"
	"arturgudiev/dashboard/ent/worklinestate"
	"arturgudiev/dashboard/models"
	"arturgudiev/dashboard/repositories"
)

var (
	ErrWorkLineInvalidContainer = errors.New("work line can start only for a task, problem, or question")
	ErrWorkLineInvalidItem      = errors.New("item must be a task, problem, or question")
	ErrWorkLineItemNotInScope   = errors.New("item is not in this line's container")
	ErrWorkLineItemDone         = errors.New("item is already done")
	ErrWorkLineDescriptionEmpty = errors.New("description is required")
	ErrWorkLineFinishNeedsText  = errors.New("solution or answer is required")
	ErrWorkLineActiveMissing    = errors.New("no active item on the line")
	ErrWorkLineQueueMissing     = repositories.ErrWorkLineQueueMissing
)

type WorkLineItemRef struct {
	Type schema.ContainerType `json:"type"`
	ID   int                  `json:"id"`
}

type WorkLineStorageView struct {
	Type        schema.ContainerType `json:"type"`
	ID          int                  `json:"id"`
	Description string               `json:"description"`
	Done        bool                 `json:"done"`
	AddedAt     time.Time            `json:"added_at"`
	PlacedAt    *time.Time           `json:"placed_at,omitempty"`
}

type WorkLineQueueView struct {
	ID          int       `json:"id"`
	TaskID      int       `json:"task_id"`
	Description string    `json:"description"`
	AddedAt     time.Time `json:"added_at"`
}

type WorkLineEventView struct {
	ID            int                   `json:"id"`
	Kind          string                `json:"kind"`
	OccurredAt    time.Time             `json:"occurred_at"`
	EndedAt       *time.Time            `json:"ended_at,omitempty"`
	ItemType      *schema.ContainerType `json:"item_type,omitempty"`
	ItemID        *int                  `json:"item_id,omitempty"`
	ParentEventID *int                  `json:"parent_event_id,omitempty"`
	DistractionID *int                  `json:"distraction_id,omitempty"`
	Description   string                `json:"description"`
	DurationMs    *int64                `json:"duration_ms,omitempty"`
}

type WorkLineStateView struct {
	Kind      string     `json:"kind"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
}

type WorkLineCandidate struct {
	Type        schema.ContainerType `json:"type"`
	ID          int                  `json:"id"`
	Description string               `json:"description"`
}

type WorkLineSnapshot struct {
	ID                    int                    `json:"id"`
	UserID                int                    `json:"user_id"`
	ContainerType         schema.ContainerType   `json:"container_type"`
	ContainerID           int                    `json:"container_id"`
	ContainerDescription  string                 `json:"container_description"`
	StartedAt             time.Time              `json:"started_at"`
	EndedAt               *time.Time             `json:"ended_at,omitempty"`
	ActiveItemType        *schema.ContainerType  `json:"active_item_type,omitempty"`
	ActiveItemID          *int                   `json:"active_item_id,omitempty"`
	ActiveItemDescription string                 `json:"active_item_description,omitempty"`
	State                 *string                `json:"state,omitempty"`
	States                []WorkLineStateView    `json:"states"`
	Storage               []WorkLineStorageView  `json:"storage"`
	Queue                 []WorkLineQueueView    `json:"queue"`
	Events                []WorkLineEventView    `json:"events"`
	Candidates            []WorkLineCandidate    `json:"candidates"`
}

type WorkLineService struct {
	client       *ent.Client
	lines        *repositories.WorkLinesRepository
	tasks        *TaskService
	problems     *ProblemService
	questions    *QuestionService
	containers   *ContainerService
	children     *ChildContainerRepository
	distractions *DistractionService
	taskRepo     *TasksRepository
	problemRepo  *ProblemsRepository
}

func NewWorkLineService(
	client *ent.Client,
	lines *repositories.WorkLinesRepository,
	tasks *TaskService,
	problems *ProblemService,
	questions *QuestionService,
	containers *ContainerService,
	children *ChildContainerRepository,
	distractions *DistractionService,
	taskRepo *TasksRepository,
	problemRepo *ProblemsRepository,
) *WorkLineService {
	return &WorkLineService{
		client:       client,
		lines:        lines,
		tasks:        tasks,
		problems:     problems,
		questions:    questions,
		containers:   containers,
		children:     children,
		distractions: distractions,
		taskRepo:     taskRepo,
		problemRepo:  problemRepo,
	}
}

func ParseWorkLineContainerType(raw string) (schema.ContainerType, error) {
	switch schema.ContainerType(strings.TrimSpace(raw)) {
	case schema.ContainerTypeTask, schema.ContainerTypeProblem, schema.ContainerTypeQuestion:
		return schema.ContainerType(strings.TrimSpace(raw)), nil
	default:
		return "", ErrWorkLineInvalidContainer
	}
}

func ParseWorkLineItemType(raw string) (schema.ContainerType, error) {
	return ParseWorkLineContainerType(raw)
}

func ParseWorkLineStateKind(raw string) (*worklinestate.Kind, error) {
	kind := strings.TrimSpace(raw)
	if kind == "" {
		return nil, nil
	}
	value := worklinestate.Kind(kind)
	if err := worklinestate.KindValidator(value); err != nil {
		return nil, err
	}
	return &value, nil
}

func (s *WorkLineService) Start(ctx context.Context, userID int, containerType schema.ContainerType, containerID int, storage []WorkLineItemRef) (*WorkLineSnapshot, error) {
	if _, err := ParseWorkLineContainerType(string(containerType)); err != nil {
		return nil, err
	}
	if _, err := s.itemMeta(ctx, containerType, containerID); err != nil {
		return nil, err
	}
	line, err := s.lines.Start(ctx, userID, containerType, containerID)
	if err != nil {
		return nil, err
	}
	if err := s.addStorageItems(ctx, line, storage); err != nil {
		return nil, err
	}
	return s.snapshot(ctx, line)
}

func (s *WorkLineService) Current(ctx context.Context, userID int) (*WorkLineSnapshot, error) {
	line, err := s.lines.Current(ctx, userID)
	if err != nil || line == nil {
		return nil, err
	}
	return s.snapshot(ctx, line)
}

func (s *WorkLineService) Close(ctx context.Context, userID int) (*WorkLineSnapshot, error) {
	line, err := s.lines.Close(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.snapshot(ctx, line)
}

func (s *WorkLineService) SetState(ctx context.Context, userID int, kind string) (*WorkLineSnapshot, error) {
	parsed, err := ParseWorkLineStateKind(kind)
	if err != nil {
		return nil, err
	}
	line, err := s.lines.SetState(ctx, userID, parsed)
	if err != nil {
		return nil, err
	}
	return s.snapshot(ctx, line)
}

func (s *WorkLineService) AddStorage(ctx context.Context, userID int, items []WorkLineItemRef) (*WorkLineSnapshot, error) {
	line, err := s.requireOpen(ctx, userID)
	if err != nil {
		return nil, err
	}
	if err := s.addStorageItems(ctx, line, items); err != nil {
		return nil, err
	}
	return s.snapshot(ctx, line)
}

func (s *WorkLineService) Place(ctx context.Context, userID int, itemType schema.ContainerType, itemID int) (*WorkLineSnapshot, error) {
	line, err := s.requireOpen(ctx, userID)
	if err != nil {
		return nil, err
	}
	if _, err := ParseWorkLineItemType(string(itemType)); err != nil {
		return nil, err
	}
	stored, err := s.lines.StorageItem(ctx, line.ID, itemType, itemID)
	if err != nil {
		return nil, err
	}
	meta, err := s.itemMeta(ctx, itemType, itemID)
	if err != nil {
		return nil, err
	}
	if meta.Done {
		return nil, ErrWorkLineItemDone
	}
	if stored.PlacedAt == nil {
		if _, err := s.lines.MarkStoragePlaced(ctx, stored.ID); err != nil {
			return nil, err
		}
	}
	if err := s.startItem(ctx, line, itemType, itemID, meta.Description); err != nil {
		return nil, err
	}
	line, err = s.lines.Current(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.snapshot(ctx, line)
}

type CreateWorkLineTaskInput struct {
	Description string
	Done        bool
	Work        bool
}

func (s *WorkLineService) CreateTask(ctx context.Context, userID int, input CreateWorkLineTaskInput) (*WorkLineSnapshot, error) {
	line, err := s.requireOpen(ctx, userID)
	if err != nil {
		return nil, err
	}
	description := strings.TrimSpace(input.Description)
	if description == "" {
		return nil, ErrWorkLineDescriptionEmpty
	}
	if input.Work && input.Done {
		return nil, fmt.Errorf("%w: a work task cannot start already done", ErrWorkLineInvalidItem)
	}

	parent := s.taskParent(line)
	if input.Work {
		if existing, err := s.openChildByDescription(ctx, parent, description); err != nil {
			return nil, err
		} else if existing != nil {
			if err := s.startItem(ctx, line, schema.ContainerTypeTask, existing.ID, existing.Description); err != nil {
				return nil, err
			}
			line, err = s.lines.Current(ctx, userID)
			if err != nil {
				return nil, err
			}
			return s.snapshot(ctx, line)
		}
	}

	created, err := s.tasks.AddTask(ctx, models.TaskShort{Description: description}, parent)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	itemType := schema.ContainerTypeTask
	underActive := line.ActiveItemID != nil && parent != nil && parent.Type == *line.ActiveItemType && parent.ID == *line.ActiveItemID

	if input.Work {
		if err := s.startItem(ctx, line, itemType, created.ID, description); err != nil {
			return nil, err
		}
	} else if input.Done {
		if _, err := s.tasks.FinishTaskById(ctx, created.ID); err != nil {
			return nil, err
		}
		kind := worklineevent.KindItemDone
		var parentEventID *int
		if underActive {
			kind = worklineevent.KindSubtaskDone
			parentEventID = s.parentStartEventID(ctx, line)
		}
		if _, err := s.lines.AddEvent(ctx, line.ID, repositories.WorkLineEventInput{
			Kind:          kind,
			OccurredAt:    now,
			ItemType:      &itemType,
			ItemID:        &created.ID,
			ParentEventID: parentEventID,
			Description:   description,
		}); err != nil {
			return nil, err
		}
	} else {
		kind := worklineevent.KindItemStarted
		var parentEventID *int
		if underActive {
			kind = worklineevent.KindSubtaskStarted
			parentEventID = s.parentStartEventID(ctx, line)
		}
		if _, err := s.lines.AddEvent(ctx, line.ID, repositories.WorkLineEventInput{
			Kind:          kind,
			OccurredAt:    now,
			ItemType:      &itemType,
			ItemID:        &created.ID,
			ParentEventID: parentEventID,
			Description:   description,
		}); err != nil {
			return nil, err
		}
	}

	line, err = s.lines.Current(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.snapshot(ctx, line)
}

func (s *WorkLineService) AddQueueTask(ctx context.Context, userID int, description string) (*WorkLineSnapshot, error) {
	line, err := s.requireOpen(ctx, userID)
	if err != nil {
		return nil, err
	}
	description = strings.TrimSpace(description)
	if description == "" {
		return nil, ErrWorkLineDescriptionEmpty
	}
	parent := &models.ContainerDescription{Type: line.ContainerType, ID: line.ContainerID}
	created, err := s.tasks.AddTask(ctx, models.TaskShort{Description: description}, parent)
	if err != nil {
		return nil, err
	}
	if _, err := s.lines.AddQueueItem(ctx, line.ID, created.ID); err != nil {
		return nil, err
	}
	return s.snapshot(ctx, line)
}

func (s *WorkLineService) FinishQueueTask(ctx context.Context, userID int, queueID int) (*WorkLineSnapshot, error) {
	line, err := s.requireOpen(ctx, userID)
	if err != nil {
		return nil, err
	}
	item, err := s.lines.QueueItem(ctx, line.ID, queueID)
	if err != nil {
		return nil, err
	}
	if _, err := s.FinishItem(ctx, userID, schema.ContainerTypeTask, item.TaskID, ""); err != nil {
		return nil, err
	}
	if err := s.lines.DeleteQueueItem(ctx, item.ID); err != nil {
		return nil, err
	}
	line, err = s.lines.Current(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.snapshot(ctx, line)
}

func (s *WorkLineService) WorkQueueTask(ctx context.Context, userID int, queueID int) (*WorkLineSnapshot, error) {
	line, err := s.requireOpen(ctx, userID)
	if err != nil {
		return nil, err
	}
	item, err := s.lines.QueueItem(ctx, line.ID, queueID)
	if err != nil {
		return nil, err
	}
	if _, err := s.StartItem(ctx, userID, schema.ContainerTypeTask, item.TaskID); err != nil {
		return nil, err
	}
	if err := s.lines.DeleteQueueItem(ctx, item.ID); err != nil {
		return nil, err
	}
	line, err = s.lines.Current(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.snapshot(ctx, line)
}

func (s *WorkLineService) FinishItem(ctx context.Context, userID int, itemType schema.ContainerType, itemID int, text string) (*WorkLineSnapshot, error) {
	line, err := s.requireOpen(ctx, userID)
	if err != nil {
		return nil, err
	}
	if _, err := ParseWorkLineItemType(string(itemType)); err != nil {
		return nil, err
	}
	meta, err := s.itemMeta(ctx, itemType, itemID)
	if err != nil {
		return nil, err
	}
	if meta.Done {
		return nil, ErrWorkLineItemDone
	}

	switch itemType {
	case schema.ContainerTypeTask:
		if _, err := s.tasks.FinishTaskById(ctx, itemID); err != nil {
			return nil, err
		}
	case schema.ContainerTypeProblem:
		if strings.TrimSpace(text) == "" {
			return nil, ErrWorkLineFinishNeedsText
		}
		if _, err := s.problems.SolveProblem(ctx, itemID, strings.TrimSpace(text)); err != nil {
			return nil, err
		}
	case schema.ContainerTypeQuestion:
		if strings.TrimSpace(text) == "" {
			return nil, ErrWorkLineFinishNeedsText
		}
		if _, err := s.questions.AnswerQuestion(ctx, itemID, strings.TrimSpace(text)); err != nil {
			return nil, err
		}
	}

	now := time.Now().UTC()
	kind := worklineevent.KindItemDone
	var parentEventID *int
	if parentType, parentID, parentErr := s.containers.GetParentCommon(ctx, itemType, itemID); parentErr == nil && parentType != nil {
		if *parentType != line.ContainerType || parentID != line.ContainerID {
			kind = worklineevent.KindSubtaskDone
			if event, err := s.lines.LatestStartEvent(ctx, line.ID, *parentType, parentID); err == nil && event != nil {
				parentEventID = &event.ID
			}
		}
	} else if line.ActiveItemID != nil && !(line.ActiveItemType != nil && *line.ActiveItemType == itemType && *line.ActiveItemID == itemID) {
		if s.isChildOfActive(ctx, line, itemType, itemID) {
			kind = worklineevent.KindSubtaskDone
			parentEventID = s.parentStartEventID(ctx, line)
		}
	}
	if _, err := s.lines.AddEvent(ctx, line.ID, repositories.WorkLineEventInput{
		Kind:          kind,
		OccurredAt:    now,
		ItemType:      &itemType,
		ItemID:        &itemID,
		ParentEventID: parentEventID,
		Description:   meta.Description,
	}); err != nil {
		return nil, err
	}
	if line.ActiveItemType != nil && line.ActiveItemID != nil && *line.ActiveItemType == itemType && *line.ActiveItemID == itemID {
		if err := s.restoreParentActive(ctx, line, itemType, itemID); err != nil {
			return nil, err
		}
	}

	line, err = s.lines.Current(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.snapshot(ctx, line)
}

func (s *WorkLineService) AddDistraction(ctx context.Context, userID int, durationMs int64, description string) (*WorkLineSnapshot, error) {
	line, err := s.requireOpen(ctx, userID)
	if err != nil {
		return nil, err
	}
	recorded, err := s.distractions.Add(ctx, durationMs, description)
	if err != nil {
		return nil, err
	}
	ended := recorded.CreatedAt.UTC()
	started := ended.Add(-time.Duration(recorded.DurationMs) * time.Millisecond)
	duration := recorded.DurationMs
	distractionID := recorded.ID
	if _, err := s.lines.AddEvent(ctx, line.ID, repositories.WorkLineEventInput{
		Kind:          worklineevent.KindDistraction,
		OccurredAt:    started,
		EndedAt:       &ended,
		DistractionID: &distractionID,
		Description:   recorded.Description,
		DurationMs:    &duration,
	}); err != nil {
		return nil, err
	}
	return s.snapshot(ctx, line)
}

func (s *WorkLineService) requireOpen(ctx context.Context, userID int) (*ent.WorkLine, error) {
	line, err := s.lines.Current(ctx, userID)
	if err != nil {
		return nil, err
	}
	if line == nil {
		return nil, repositories.ErrNoOpenWorkLine
	}
	return line, nil
}

func (s *WorkLineService) addStorageItems(ctx context.Context, line *ent.WorkLine, items []WorkLineItemRef) error {
	for _, item := range items {
		if _, err := ParseWorkLineItemType(string(item.Type)); err != nil {
			return err
		}
		if item.ID <= 0 {
			return ErrWorkLineInvalidItem
		}
		if !s.inLineScope(ctx, line, item.Type, item.ID) {
			return ErrWorkLineItemNotInScope
		}
		if _, err := s.itemMeta(ctx, item.Type, item.ID); err != nil {
			return err
		}
		if _, err := s.lines.AddStorageItem(ctx, line.ID, item.Type, item.ID); err != nil {
			if errors.Is(err, repositories.ErrWorkLineStorageDuplicate) {
				continue
			}
			return err
		}
	}
	return nil
}

func (s *WorkLineService) StartItem(ctx context.Context, userID int, itemType schema.ContainerType, itemID int) (*WorkLineSnapshot, error) {
	line, err := s.requireOpen(ctx, userID)
	if err != nil {
		return nil, err
	}
	if _, err := ParseWorkLineItemType(string(itemType)); err != nil {
		return nil, err
	}
	if !s.inLineScope(ctx, line, itemType, itemID) && !s.inLineTree(ctx, line, itemType, itemID) {
		return nil, ErrWorkLineItemNotInScope
	}
	meta, err := s.itemMeta(ctx, itemType, itemID)
	if err != nil {
		return nil, err
	}
	if meta.Done {
		return nil, ErrWorkLineItemDone
	}
	if err := s.startItem(ctx, line, itemType, itemID, meta.Description); err != nil {
		return nil, err
	}
	line, err = s.lines.Current(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.snapshot(ctx, line)
}

func (s *WorkLineService) startItem(ctx context.Context, line *ent.WorkLine, itemType schema.ContainerType, itemID int, description string) error {
	kind := worklineevent.KindItemStarted
	var parentEventID *int
	if line.ActiveItemType != nil && line.ActiveItemID != nil &&
		!(*line.ActiveItemType == itemType && *line.ActiveItemID == itemID) &&
		s.isChild(ctx, *line.ActiveItemType, *line.ActiveItemID, itemType, itemID) {
		kind = worklineevent.KindSubtaskStarted
		parentEventID = s.parentStartEventID(ctx, line)
	}
	if _, err := s.lines.SetActive(ctx, line.ID, itemType, itemID); err != nil {
		return err
	}
	_, err := s.lines.AddEvent(ctx, line.ID, repositories.WorkLineEventInput{
		Kind:          kind,
		OccurredAt:    time.Now().UTC(),
		ItemType:      &itemType,
		ItemID:        &itemID,
		ParentEventID: parentEventID,
		Description:   description,
	})
	return err
}

func (s *WorkLineService) restoreParentActive(ctx context.Context, line *ent.WorkLine, itemType schema.ContainerType, itemID int) error {
	parentType, parentID, err := s.containers.GetParentCommon(ctx, itemType, itemID)
	if err == nil && parentType != nil && (*parentType != line.ContainerType || parentID != line.ContainerID) {
		meta, metaErr := s.itemMeta(ctx, *parentType, parentID)
		if metaErr == nil && !meta.Done && s.inLineTree(ctx, line, *parentType, parentID) {
			_, err := s.lines.SetActive(ctx, line.ID, *parentType, parentID)
			return err
		}
	}
	_, err = s.lines.ClearActive(ctx, line.ID)
	return err
}

func (s *WorkLineService) openChildByDescription(ctx context.Context, parent *models.ContainerDescription, description string) (*workLineItemMeta, error) {
	if parent == nil || parent.Type != schema.ContainerTypeTask {
		return nil, nil
	}
	relations, err := s.children.GetChildContainers(ctx, parent.Type, parent.ID, schema.ContainerTypeTask)
	if err != nil {
		return nil, err
	}
	target := strings.ToLower(strings.TrimSpace(description))
	for _, relation := range relations {
		meta, err := s.itemMeta(ctx, schema.ContainerTypeTask, relation.ChildID)
		if err != nil || meta.Done {
			continue
		}
		if strings.ToLower(strings.TrimSpace(meta.Description)) == target {
			return &workLineItemMeta{Description: meta.Description, Done: false, ID: relation.ChildID}, nil
		}
	}
	return nil, nil
}

func (s *WorkLineService) taskParent(line *ent.WorkLine) *models.ContainerDescription {
	if line.ActiveItemType != nil && line.ActiveItemID != nil {
		return &models.ContainerDescription{Type: *line.ActiveItemType, ID: *line.ActiveItemID}
	}
	return &models.ContainerDescription{Type: line.ContainerType, ID: line.ContainerID}
}

func (s *WorkLineService) parentStartEventID(ctx context.Context, line *ent.WorkLine) *int {
	if line.ActiveItemType == nil || line.ActiveItemID == nil {
		return nil
	}
	event, err := s.lines.LatestStartEvent(ctx, line.ID, *line.ActiveItemType, *line.ActiveItemID)
	if err != nil || event == nil {
		return nil
	}
	return &event.ID
}

func (s *WorkLineService) inLineTree(ctx context.Context, line *ent.WorkLine, itemType schema.ContainerType, itemID int) bool {
	if itemType == line.ContainerType && itemID == line.ContainerID {
		return true
	}
	currentType := itemType
	currentID := itemID
	for range 12 {
		parentType, parentID, err := s.containers.GetParentCommon(ctx, currentType, currentID)
		if err != nil || parentType == nil {
			return false
		}
		if *parentType == line.ContainerType && parentID == line.ContainerID {
			return true
		}
		currentType = *parentType
		currentID = parentID
	}
	return false
}

func (s *WorkLineService) inLineScope(ctx context.Context, line *ent.WorkLine, itemType schema.ContainerType, itemID int) bool {
	if s.isChild(ctx, line.ContainerType, line.ContainerID, itemType, itemID) {
		return true
	}
	if line.ActiveItemType != nil && line.ActiveItemID != nil {
		return s.isChild(ctx, *line.ActiveItemType, *line.ActiveItemID, itemType, itemID)
	}
	return false
}

func (s *WorkLineService) isChildOfActive(ctx context.Context, line *ent.WorkLine, itemType schema.ContainerType, itemID int) bool {
	if line.ActiveItemType == nil || line.ActiveItemID == nil {
		return false
	}
	return s.isChild(ctx, *line.ActiveItemType, *line.ActiveItemID, itemType, itemID)
}

func (s *WorkLineService) isChild(ctx context.Context, parentType schema.ContainerType, parentID int, childType schema.ContainerType, childID int) bool {
	exists, err := s.client.ContainerChild.Query().
		Where(
			containerchild.ParentTypeEQ(parentType),
			containerchild.ParentIDEQ(parentID),
			containerchild.ChildTypeEQ(childType),
			containerchild.ChildIDEQ(childID),
		).
		Exist(ctx)
	return err == nil && exists
}

type workLineItemMeta struct {
	ID          int
	Description string
	Done        bool
}

func (s *WorkLineService) itemMeta(ctx context.Context, itemType schema.ContainerType, itemID int) (*workLineItemMeta, error) {
	switch itemType {
	case schema.ContainerTypeTask:
		task, err := s.taskRepo.GetTask(ctx, itemID)
		if err != nil {
			return nil, err
		}
		return &workLineItemMeta{ID: task.ID, Description: task.Description, Done: task.Done}, nil
	case schema.ContainerTypeProblem:
		problem, err := s.problemRepo.GetProblem(ctx, itemID)
		if err != nil {
			return nil, err
		}
		return &workLineItemMeta{ID: problem.ID, Description: problem.Description, Done: problem.Solution != nil}, nil
	case schema.ContainerTypeQuestion:
		question, err := s.client.Question.Get(ctx, itemID)
		if err != nil {
			return nil, err
		}
		return &workLineItemMeta{ID: question.ID, Description: question.Description, Done: question.Answer != nil}, nil
	default:
		return nil, ErrWorkLineInvalidItem
	}
}

func (s *WorkLineService) snapshot(ctx context.Context, line *ent.WorkLine) (*WorkLineSnapshot, error) {
	containerDescription := ""
	if desc, err := s.containers.GetDescription(ctx, line.ContainerType, line.ContainerID); err == nil && desc != nil {
		containerDescription = *desc
	}

	states, err := s.lines.States(ctx, line.ID)
	if err != nil {
		return nil, err
	}
	stateViews := make([]WorkLineStateView, 0, len(states))
	var currentState *string
	for _, state := range states {
		stateViews = append(stateViews, WorkLineStateView{
			Kind:      string(state.Kind),
			StartedAt: state.StartedAt,
			EndedAt:   state.EndedAt,
		})
		if state.EndedAt == nil {
			kind := string(state.Kind)
			currentState = &kind
		}
	}

	storageRows, err := s.lines.StorageItems(ctx, line.ID)
	if err != nil {
		return nil, err
	}
	storage := make([]WorkLineStorageView, 0, len(storageRows))
	storedKeys := map[string]struct{}{}
	for _, row := range storageRows {
		meta, err := s.itemMeta(ctx, row.ItemType, row.ItemID)
		description := ""
		done := false
		if err == nil {
			description = meta.Description
			done = meta.Done
		}
		storage = append(storage, WorkLineStorageView{
			Type:        row.ItemType,
			ID:          row.ItemID,
			Description: description,
			Done:        done,
			AddedAt:     row.AddedAt,
			PlacedAt:    row.PlacedAt,
		})
		storedKeys[storageKey(row.ItemType, row.ItemID)] = struct{}{}
	}

	queueRows, err := s.lines.QueueItems(ctx, line.ID)
	if err != nil {
		return nil, err
	}
	queue := make([]WorkLineQueueView, 0, len(queueRows))
	for _, row := range queueRows {
		meta, err := s.itemMeta(ctx, schema.ContainerTypeTask, row.TaskID)
		if err != nil || meta.Done {
			continue
		}
		queue = append(queue, WorkLineQueueView{
			ID:          row.ID,
			TaskID:      row.TaskID,
			Description: meta.Description,
			AddedAt:     row.AddedAt,
		})
	}

	events, err := s.lines.Events(ctx, line.ID)
	if err != nil {
		return nil, err
	}
	eventViews := make([]WorkLineEventView, 0, len(events))
	for _, event := range events {
		eventViews = append(eventViews, WorkLineEventView{
			ID:            event.ID,
			Kind:          string(event.Kind),
			OccurredAt:    event.OccurredAt,
			EndedAt:       event.EndedAt,
			ItemType:      event.ItemType,
			ItemID:        event.ItemID,
			ParentEventID: event.ParentEventID,
			DistractionID: event.DistractionID,
			Description:   event.Description,
			DurationMs:    event.DurationMs,
		})
	}

	activeDescription := ""
	if line.ActiveItemType != nil && line.ActiveItemID != nil {
		if meta, err := s.itemMeta(ctx, *line.ActiveItemType, *line.ActiveItemID); err == nil {
			activeDescription = meta.Description
		}
	}

	candidates, err := s.candidates(ctx, line, storedKeys)
	if err != nil {
		return nil, err
	}

	return &WorkLineSnapshot{
		ID:                    line.ID,
		UserID:                line.UserID,
		ContainerType:         line.ContainerType,
		ContainerID:           line.ContainerID,
		ContainerDescription:  containerDescription,
		StartedAt:             line.StartedAt,
		EndedAt:               line.EndedAt,
		ActiveItemType:        line.ActiveItemType,
		ActiveItemID:          line.ActiveItemID,
		ActiveItemDescription: activeDescription,
		State:                 currentState,
		States:                stateViews,
		Storage:               storage,
		Queue:                 queue,
		Events:                eventViews,
		Candidates:            candidates,
	}, nil
}

func (s *WorkLineService) candidates(ctx context.Context, line *ent.WorkLine, storedKeys map[string]struct{}) ([]WorkLineCandidate, error) {
	out := make([]WorkLineCandidate, 0)
	seen := map[string]struct{}{}
	appendFrom := func(parentType schema.ContainerType, parentID int) error {
		for _, childType := range []schema.ContainerType{schema.ContainerTypeTask, schema.ContainerTypeProblem, schema.ContainerTypeQuestion} {
			relations, err := s.children.GetChildContainers(ctx, parentType, parentID, childType)
			if err != nil {
				return err
			}
			for _, relation := range relations {
				key := storageKey(childType, relation.ChildID)
				if _, ok := storedKeys[key]; ok {
					continue
				}
				if _, ok := seen[key]; ok {
					continue
				}
				meta, err := s.itemMeta(ctx, childType, relation.ChildID)
				if err != nil || meta.Done {
					continue
				}
				seen[key] = struct{}{}
				out = append(out, WorkLineCandidate{
					Type:        childType,
					ID:          relation.ChildID,
					Description: meta.Description,
				})
			}
		}
		return nil
	}
	if err := appendFrom(line.ContainerType, line.ContainerID); err != nil {
		return nil, err
	}
	events, err := s.lines.Events(ctx, line.ID)
	if err != nil {
		return nil, err
	}
	for _, event := range events {
		if event.ItemType == nil || event.ItemID == nil {
			continue
		}
		if event.Kind != worklineevent.KindItemStarted && event.Kind != worklineevent.KindSubtaskStarted {
			continue
		}
		if err := appendFrom(*event.ItemType, *event.ItemID); err != nil {
			return nil, err
		}
	}
	if line.ActiveItemType != nil && line.ActiveItemID != nil {
		if err := appendFrom(*line.ActiveItemType, *line.ActiveItemID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func storageKey(itemType schema.ContainerType, itemID int) string {
	return fmt.Sprintf("%s:%d", itemType, itemID)
}
