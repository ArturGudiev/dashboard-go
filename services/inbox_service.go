package services

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/epic"
	"arturgudiev/dashboard/ent/inboxitem"
	"arturgudiev/dashboard/ent/schema"
	"arturgudiev/dashboard/ent/story"
	"arturgudiev/dashboard/ent/task"
	"arturgudiev/dashboard/models"
)

var (
	ErrInboxInvalid  = errors.New("invalid inbox request")
	ErrInboxNotFound = errors.New("not found")
)

// "task 1354", "task-1354", and "Task1354" all count as a container reference.
var containerRefPattern = regexp.MustCompile(`(?i)^(epic|story|task)(?:[\s\-]+)?(\d+)$`)

type InboxItemView struct {
	ID          int       `json:"id"`
	ItemType    string    `json:"itemType"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
}

type ContainerMatch struct {
	Type        string `json:"type"`
	ID          int    `json:"id"`
	Description string `json:"description"`
}

type InboxMoveResult struct {
	Moved int `json:"moved"`
}

type InboxService struct {
	client    *ent.Client
	tasks     *TaskService
	questions *QuestionService
	problems  *ProblemService
}

func NewInboxService(
	client *ent.Client,
	tasks *TaskService,
	questions *QuestionService,
	problems *ProblemService,
) *InboxService {
	return &InboxService{
		client:    client,
		tasks:     tasks,
		questions: questions,
		problems:  problems,
	}
}

func (s *InboxService) List(ctx context.Context) ([]InboxItemView, error) {
	rows, err := s.client.InboxItem.Query().
		Order(inboxitem.ByCreatedAt(sql.OrderDesc()), inboxitem.ByID(sql.OrderDesc())).
		All(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]InboxItemView, 0, len(rows))
	for _, row := range rows {
		items = append(items, inboxItemView(row))
	}
	return items, nil
}

func (s *InboxService) Add(ctx context.Context, itemTypeRaw string, description string) (*InboxItemView, error) {
	itemType, err := normalizeInboxItemType(itemTypeRaw)
	if err != nil {
		return nil, err
	}
	description = strings.TrimSpace(description)
	if description == "" {
		return nil, fmt.Errorf("%w: description is required", ErrInboxInvalid)
	}
	row, err := s.client.InboxItem.Create().
		SetItemType(itemType).
		SetDescription(description).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	view := inboxItemView(row)
	return &view, nil
}

func (s *InboxService) Delete(ctx context.Context, id int) error {
	err := s.client.InboxItem.DeleteOneID(id).Exec(ctx)
	if ent.IsNotFound(err) {
		return fmt.Errorf("%w: inbox item %d", ErrInboxNotFound, id)
	}
	return err
}

func (s *InboxService) Move(ctx context.Context, ids []int, parent models.ContainerDescription) (*InboxMoveResult, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: select at least one item", ErrInboxInvalid)
	}
	parentType, err := normalizeInboxParentType(string(parent.Type))
	if err != nil {
		return nil, err
	}
	if parent.ID <= 0 {
		return nil, fmt.Errorf("%w: parent id is required", ErrInboxInvalid)
	}
	parent.Type = parentType
	if err := s.requireParent(ctx, parent); err != nil {
		return nil, err
	}

	seen := map[int]struct{}{}
	ordered := make([]int, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, fmt.Errorf("%w: inbox item id", ErrInboxInvalid)
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ordered = append(ordered, id)
	}

	moved := 0
	for _, id := range ordered {
		row, err := s.client.InboxItem.Get(ctx, id)
		if ent.IsNotFound(err) {
			return nil, fmt.Errorf("%w: inbox item %d", ErrInboxNotFound, id)
		}
		if err != nil {
			return nil, err
		}
		if err := s.createInParent(ctx, row, &parent); err != nil {
			return nil, err
		}
		if err := s.client.InboxItem.DeleteOneID(id).Exec(ctx); err != nil {
			return nil, err
		}
		moved++
	}
	return &InboxMoveResult{Moved: moved}, nil
}

func (s *InboxService) SearchContainers(ctx context.Context, query string) ([]ContainerMatch, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []ContainerMatch{}, nil
	}

	matches := make([]ContainerMatch, 0, 12)
	seen := map[string]struct{}{}
	add := func(match *ContainerMatch) {
		if match == nil {
			return
		}
		key := match.Type + ":" + strconv.Itoa(match.ID)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		matches = append(matches, *match)
	}

	if refType, refID, ok := parseContainerRef(query); ok {
		match, err := s.containerByID(ctx, refType, refID)
		if err != nil {
			return nil, err
		}
		add(match)
		return matches, nil
	}

	preferred, descriptionQuery, hasType := splitLeadingContainerType(query)
	searchText := query
	typeOrder := []string{"task", "story", "epic"}
	if hasType {
		searchText = descriptionQuery
		typeOrder = containerTypesWithPreferredFirst(preferred)
	}

	if !hasType {
		if id, err := strconv.Atoi(query); err == nil && id > 0 {
			for _, containerType := range typeOrder {
				match, err := s.containerByID(ctx, containerType, id)
				if err != nil {
					return nil, err
				}
				add(match)
			}
		}
	}

	for _, containerType := range typeOrder {
		text := searchText
		limit := 8
		// "epic Projects" lists matching epics first, then other types that also match Projects.
		if hasType && containerType == preferred {
			limit = 12
		}
		if text == "" && hasType && containerType != preferred {
			text = preferred
		}
		found, err := s.matchesByDescription(ctx, containerType, text, limit)
		if err != nil {
			return nil, err
		}
		for i := range found {
			add(&found[i])
		}
	}

	if len(matches) > 20 {
		matches = matches[:20]
	}
	return matches, nil
}

func (s *InboxService) matchesByDescription(ctx context.Context, containerType, text string, limit int) ([]ContainerMatch, error) {
	switch containerType {
	case "task":
		query := s.client.Task.Query()
		if text != "" {
			query = query.Where(task.DescriptionContainsFold(text))
		}
		rows, err := query.Order(task.ByID(sql.OrderDesc())).Limit(limit).All(ctx)
		if err != nil {
			return nil, err
		}
		matches := make([]ContainerMatch, 0, len(rows))
		for _, row := range rows {
			matches = append(matches, ContainerMatch{Type: "task", ID: row.ID, Description: row.Description})
		}
		return matches, nil
	case "story":
		query := s.client.Story.Query()
		if text != "" {
			query = query.Where(story.DescriptionContainsFold(text))
		}
		rows, err := query.Order(story.ByID(sql.OrderDesc())).Limit(limit).All(ctx)
		if err != nil {
			return nil, err
		}
		matches := make([]ContainerMatch, 0, len(rows))
		for _, row := range rows {
			matches = append(matches, ContainerMatch{Type: "story", ID: row.ID, Description: row.Description})
		}
		return matches, nil
	case "epic":
		query := s.client.Epic.Query()
		if text != "" {
			query = query.Where(epic.DescriptionContainsFold(text))
		}
		rows, err := query.Order(epic.ByID(sql.OrderDesc())).Limit(limit).All(ctx)
		if err != nil {
			return nil, err
		}
		matches := make([]ContainerMatch, 0, len(rows))
		for _, row := range rows {
			matches = append(matches, ContainerMatch{Type: "epic", ID: row.ID, Description: row.Description})
		}
		return matches, nil
	default:
		return nil, fmt.Errorf("%w: parent must be an epic, story, or task", ErrInboxInvalid)
	}
}

func containerTypesWithPreferredFirst(preferred string) []string {
	order := []string{preferred}
	for _, containerType := range []string{"epic", "story", "task"} {
		if containerType != preferred {
			order = append(order, containerType)
		}
	}
	return order
}

func splitLeadingContainerType(query string) (containerType string, rest string, ok bool) {
	fields := strings.Fields(query)
	if len(fields) == 0 {
		return "", "", false
	}
	switch strings.ToLower(fields[0]) {
	case "epic", "story", "task":
		return strings.ToLower(fields[0]), strings.TrimSpace(query[len(fields[0]):]), true
	default:
		return "", "", false
	}
}

func (s *InboxService) createInParent(ctx context.Context, row *ent.InboxItem, parent *models.ContainerDescription) error {
	switch row.ItemType {
	case inboxitem.ItemTypeTask:
		_, err := s.tasks.AddTask(ctx, models.TaskShort{
			Description: row.Description,
			Tags:        []string{},
		}, parent)
		return err
	case inboxitem.ItemTypeQuestion:
		_, err := s.questions.AddQuestion(ctx, models.QuestionShort{
			Description: row.Description,
			Tags:        []string{},
		}, parent)
		return err
	case inboxitem.ItemTypeProblem:
		_, err := s.problems.AddProblem(ctx, models.ProblemShort{
			Description: row.Description,
			Tags:        []string{},
		}, parent)
		return err
	default:
		return fmt.Errorf("%w: item type %s", ErrInboxInvalid, row.ItemType)
	}
}

func (s *InboxService) requireParent(ctx context.Context, parent models.ContainerDescription) error {
	match, err := s.containerByID(ctx, string(parent.Type), parent.ID)
	if err != nil {
		return err
	}
	if match == nil {
		return fmt.Errorf("%w: %s %d", ErrInboxNotFound, parent.Type, parent.ID)
	}
	return nil
}

func (s *InboxService) containerByID(ctx context.Context, containerType string, id int) (*ContainerMatch, error) {
	switch containerType {
	case "task":
		row, err := s.client.Task.Get(ctx, id)
		if ent.IsNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &ContainerMatch{Type: "task", ID: row.ID, Description: row.Description}, nil
	case "story":
		row, err := s.client.Story.Get(ctx, id)
		if ent.IsNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &ContainerMatch{Type: "story", ID: row.ID, Description: row.Description}, nil
	case "epic":
		row, err := s.client.Epic.Get(ctx, id)
		if ent.IsNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &ContainerMatch{Type: "epic", ID: row.ID, Description: row.Description}, nil
	default:
		return nil, fmt.Errorf("%w: parent must be an epic, story, or task", ErrInboxInvalid)
	}
}

func inboxItemView(row *ent.InboxItem) InboxItemView {
	return InboxItemView{
		ID:          row.ID,
		ItemType:    string(row.ItemType),
		Description: row.Description,
		CreatedAt:   row.CreatedAt,
	}
}

func normalizeInboxItemType(raw string) (inboxitem.ItemType, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "task":
		return inboxitem.ItemTypeTask, nil
	case "question":
		return inboxitem.ItemTypeQuestion, nil
	case "problem":
		return inboxitem.ItemTypeProblem, nil
	default:
		return "", fmt.Errorf("%w: item type must be task, question, or problem", ErrInboxInvalid)
	}
}

func normalizeInboxParentType(raw string) (schema.ContainerType, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "epic":
		return schema.ContainerTypeEpic, nil
	case "story":
		return schema.ContainerTypeStory, nil
	case "task":
		return schema.ContainerTypeTask, nil
	default:
		return "", fmt.Errorf("%w: parent must be an epic, story, or task", ErrInboxInvalid)
	}
}

func parseContainerRef(query string) (string, int, bool) {
	match := containerRefPattern.FindStringSubmatch(strings.TrimSpace(query))
	if match == nil {
		return "", 0, false
	}
	id, err := strconv.Atoi(match[2])
	if err != nil || id <= 0 {
		return "", 0, false
	}
	return strings.ToLower(match[1]), id, true
}
