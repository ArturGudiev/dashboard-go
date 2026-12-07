package services

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"entgo.io/ent/dialect/sql"

	"arturgudiev/dashboard/ent"
	"arturgudiev/dashboard/ent/epic"
	"arturgudiev/dashboard/ent/problem"
	"arturgudiev/dashboard/ent/question"
	"arturgudiev/dashboard/ent/sequenceitem"
	"arturgudiev/dashboard/ent/story"
	"arturgudiev/dashboard/ent/task"
)

var (
	ErrSequenceInvalid  = errors.New("invalid sequence request")
	ErrSequenceNotFound = errors.New("sequence target not found")
)

// SequenceEntry is one task, problem, or question in display order.
type SequenceEntry struct {
	Type        string `json:"type"`
	ID          int    `json:"id"`
	Description string `json:"description"`
}

// SequenceList is a stack or queue with its holder description.
type SequenceList struct {
	OwnerDescription string          `json:"ownerDescription"`
	Items            []SequenceEntry `json:"items"`
}

// SequenceOwner is a container that already has a stack or queue.
type SequenceOwner struct {
	Type        string `json:"type"`
	ID          int    `json:"id"`
	Description string `json:"description"`
}

// SequenceRef identifies an item to append.
type SequenceRef struct {
	Type string
	ID   int
}

type SequenceService struct {
	client *ent.Client
}

func NewSequenceService(client *ent.Client) *SequenceService {
	return &SequenceService{client: client}
}

func (s *SequenceService) List(ctx context.Context, kindRaw, ownerTypeRaw string, ownerID int) (*SequenceList, error) {
	kind, ownerType, err := parseSequenceScope(kindRaw, ownerTypeRaw, ownerID)
	if err != nil {
		return nil, err
	}
	rows, err := s.queryItems(ctx, kind, ownerType, ownerID)
	if err != nil {
		return nil, err
	}
	items, err := s.entriesFromRows(ctx, rows)
	if err != nil {
		return nil, err
	}
	ownerDescription, err := s.ownerDescription(ctx, ownerType, ownerID)
	if err != nil {
		return nil, err
	}
	return &SequenceList{OwnerDescription: ownerDescription, Items: items}, nil
}

func (s *SequenceService) Owners(ctx context.Context, kindRaw string) ([]SequenceOwner, error) {
	kind, err := parseKind(kindRaw)
	if err != nil {
		return nil, err
	}
	rows, err := s.client.SequenceItem.Query().
		Where(
			sequenceitem.KindEQ(kind),
			sequenceitem.OwnerTypeNEQ(sequenceitem.OwnerTypeGlobal),
		).
		All(ctx)
	if err != nil {
		return nil, err
	}

	type ownerKey struct {
		Type sequenceitem.OwnerType
		ID   int
	}
	seen := map[ownerKey]struct{}{}
	var keys []ownerKey
	for _, row := range rows {
		key := ownerKey{Type: row.OwnerType, ID: row.OwnerID}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}

	idsByType := map[sequenceitem.OwnerType][]int{}
	for _, key := range keys {
		idsByType[key.Type] = append(idsByType[key.Type], key.ID)
	}
	descriptions := map[ownerKey]string{}
	for ownerType, ids := range idsByType {
		loaded, err := s.loadDescriptions(ctx, string(ownerType), ids)
		if err != nil {
			return nil, err
		}
		for id, description := range loaded {
			descriptions[ownerKey{Type: ownerType, ID: id}] = description
		}
	}

	owners := make([]SequenceOwner, 0, len(keys))
	for _, key := range keys {
		owners = append(owners, SequenceOwner{
			Type:        string(key.Type),
			ID:          key.ID,
			Description: descriptions[key],
		})
	}
	sort.Slice(owners, func(i, j int) bool {
		if owners[i].Type != owners[j].Type {
			return owners[i].Type < owners[j].Type
		}
		return owners[i].ID < owners[j].ID
	})
	return owners, nil
}

func (s *SequenceService) Append(ctx context.Context, kindRaw, ownerTypeRaw string, ownerID int, refs []SequenceRef) (*SequenceList, error) {
	kind, ownerType, err := parseSequenceScope(kindRaw, ownerTypeRaw, ownerID)
	if err != nil {
		return nil, err
	}
	if len(refs) == 0 {
		return nil, fmt.Errorf("%w: no items", ErrSequenceInvalid)
	}
	if err := s.requireOwner(ctx, ownerType, ownerID); err != nil {
		return nil, err
	}

	parsed := make([]struct {
		Type sequenceitem.ItemType
		ID   int
	}, 0, len(refs))
	for _, ref := range refs {
		itemType, err := parseItemType(ref.Type)
		if err != nil {
			return nil, err
		}
		if ref.ID <= 0 {
			return nil, fmt.Errorf("%w: item id", ErrSequenceInvalid)
		}
		if err := s.requireItem(ctx, itemType, ref.ID); err != nil {
			return nil, err
		}
		parsed = append(parsed, struct {
			Type sequenceitem.ItemType
			ID   int
		}{Type: itemType, ID: ref.ID})
	}

	next, err := s.nextPosition(ctx, kind, ownerType, ownerID)
	if err != nil {
		return nil, err
	}
	for _, item := range parsed {
		exists, err := s.client.SequenceItem.Query().
			Where(
				sequenceitem.KindEQ(kind),
				sequenceitem.OwnerTypeEQ(ownerType),
				sequenceitem.OwnerIDEQ(ownerID),
				sequenceitem.ItemTypeEQ(item.Type),
				sequenceitem.ItemIDEQ(item.ID),
			).
			Exist(ctx)
		if err != nil {
			return nil, err
		}
		if exists {
			continue
		}
		if err := s.client.SequenceItem.Create().
			SetKind(kind).
			SetOwnerType(ownerType).
			SetOwnerID(ownerID).
			SetItemType(item.Type).
			SetItemID(item.ID).
			SetPosition(next).
			Exec(ctx); err != nil {
			return nil, err
		}
		next++
	}
	return s.List(ctx, kindRaw, ownerTypeRaw, ownerID)
}

func (s *SequenceService) Remove(ctx context.Context, kindRaw, ownerTypeRaw string, ownerID int, itemTypeRaw string, itemID int) (*SequenceList, error) {
	kind, ownerType, err := parseSequenceScope(kindRaw, ownerTypeRaw, ownerID)
	if err != nil {
		return nil, err
	}
	itemType, err := parseItemType(itemTypeRaw)
	if err != nil {
		return nil, err
	}
	if itemID <= 0 {
		return nil, fmt.Errorf("%w: item id", ErrSequenceInvalid)
	}
	_, err = s.client.SequenceItem.Delete().
		Where(
			sequenceitem.KindEQ(kind),
			sequenceitem.OwnerTypeEQ(ownerType),
			sequenceitem.OwnerIDEQ(ownerID),
			sequenceitem.ItemTypeEQ(itemType),
			sequenceitem.ItemIDEQ(itemID),
		).
		Exec(ctx)
	if err != nil {
		return nil, err
	}
	return s.List(ctx, kindRaw, ownerTypeRaw, ownerID)
}

func (s *SequenceService) queryItems(ctx context.Context, kind sequenceitem.Kind, ownerType sequenceitem.OwnerType, ownerID int) ([]*ent.SequenceItem, error) {
	query := s.client.SequenceItem.Query().
		Where(
			sequenceitem.KindEQ(kind),
			sequenceitem.OwnerTypeEQ(ownerType),
			sequenceitem.OwnerIDEQ(ownerID),
		)
	if kind == sequenceitem.KindStack {
		query = query.Order(sequenceitem.ByPosition(sql.OrderDesc()))
	} else {
		query = query.Order(sequenceitem.ByPosition(sql.OrderAsc()))
	}
	return query.All(ctx)
}

func (s *SequenceService) nextPosition(ctx context.Context, kind sequenceitem.Kind, ownerType sequenceitem.OwnerType, ownerID int) (int, error) {
	row, err := s.client.SequenceItem.Query().
		Where(
			sequenceitem.KindEQ(kind),
			sequenceitem.OwnerTypeEQ(ownerType),
			sequenceitem.OwnerIDEQ(ownerID),
		).
		Order(sequenceitem.ByPosition(sql.OrderDesc())).
		First(ctx)
	if ent.IsNotFound(err) {
		return 1, nil
	}
	if err != nil {
		return 0, err
	}
	return row.Position + 1, nil
}

func (s *SequenceService) entriesFromRows(ctx context.Context, rows []*ent.SequenceItem) ([]SequenceEntry, error) {
	idsByType := map[sequenceitem.ItemType][]int{}
	for _, row := range rows {
		idsByType[row.ItemType] = append(idsByType[row.ItemType], row.ItemID)
	}
	descriptions := map[sequenceitem.ItemType]map[int]string{}
	for itemType, ids := range idsByType {
		loaded, err := s.loadDescriptions(ctx, string(itemType), ids)
		if err != nil {
			return nil, err
		}
		descriptions[itemType] = loaded
	}
	items := make([]SequenceEntry, 0, len(rows))
	for _, row := range rows {
		byID := descriptions[row.ItemType]
		if byID == nil {
			continue
		}
		desc, ok := byID[row.ItemID]
		if !ok {
			// Finished items are filtered out in loadDescriptions().
			continue
		}
		items = append(items, SequenceEntry{
			Type:        string(row.ItemType),
			ID:          row.ItemID,
			Description: desc,
		})
	}
	return items, nil
}

func (s *SequenceService) ownerDescription(ctx context.Context, ownerType sequenceitem.OwnerType, ownerID int) (string, error) {
	if ownerType == sequenceitem.OwnerTypeGlobal {
		return "", nil
	}
	loaded, err := s.loadDescriptions(ctx, string(ownerType), []int{ownerID})
	if err != nil {
		return "", err
	}
	return loaded[ownerID], nil
}

func (s *SequenceService) requireOwner(ctx context.Context, ownerType sequenceitem.OwnerType, ownerID int) error {
	if ownerType == sequenceitem.OwnerTypeGlobal {
		return nil
	}
	var err error
	switch ownerType {
	case sequenceitem.OwnerTypeEpic:
		_, err = s.client.Epic.Get(ctx, ownerID)
	case sequenceitem.OwnerTypeStory:
		_, err = s.client.Story.Get(ctx, ownerID)
	case sequenceitem.OwnerTypeTask:
		_, err = s.client.Task.Get(ctx, ownerID)
	default:
		return fmt.Errorf("%w: owner type", ErrSequenceInvalid)
	}
	if ent.IsNotFound(err) {
		return fmt.Errorf("%w: %s %d", ErrSequenceNotFound, ownerType, ownerID)
	}
	return err
}

func (s *SequenceService) requireItem(ctx context.Context, itemType sequenceitem.ItemType, itemID int) error {
	var err error
	switch itemType {
	case sequenceitem.ItemTypeTask:
		_, err = s.client.Task.Get(ctx, itemID)
	case sequenceitem.ItemTypeProblem:
		_, err = s.client.Problem.Get(ctx, itemID)
	case sequenceitem.ItemTypeQuestion:
		_, err = s.client.Question.Get(ctx, itemID)
	default:
		return fmt.Errorf("%w: item type", ErrSequenceInvalid)
	}
	if ent.IsNotFound(err) {
		return fmt.Errorf("%w: %s %d", ErrSequenceNotFound, itemType, itemID)
	}
	return err
}

func (s *SequenceService) loadDescriptions(ctx context.Context, containerType string, ids []int) (map[int]string, error) {
	out := map[int]string{}
	if len(ids) == 0 {
		return out, nil
	}
	switch containerType {
	case "task":
		rows, err := s.client.Task.Query().
			Where(task.IDIn(ids...)).
			Where(task.DoneEQ(false)).
			All(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[row.ID] = row.Description
		}
	case "problem":
		rows, err := s.client.Problem.Query().
			Where(problem.IDIn(ids...)).
			Where(problem.SolutionIsNil()).
			All(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[row.ID] = row.Description
		}
	case "question":
		rows, err := s.client.Question.Query().
			Where(question.IDIn(ids...)).
			Where(question.AnswerIsNil()).
			All(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[row.ID] = row.Description
		}
	case "epic":
		rows, err := s.client.Epic.Query().Where(epic.IDIn(ids...)).All(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[row.ID] = row.Description
		}
	case "story":
		rows, err := s.client.Story.Query().Where(story.IDIn(ids...)).All(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[row.ID] = row.Description
		}
	default:
		return nil, fmt.Errorf("%w: description type %s", ErrSequenceInvalid, containerType)
	}
	return out, nil
}

func parseSequenceScope(kindRaw, ownerTypeRaw string, ownerID int) (sequenceitem.Kind, sequenceitem.OwnerType, error) {
	kind, err := parseKind(kindRaw)
	if err != nil {
		return "", "", err
	}
	ownerType, err := parseOwnerType(ownerTypeRaw)
	if err != nil {
		return "", "", err
	}
	if ownerType == sequenceitem.OwnerTypeGlobal {
		if ownerID != 0 {
			return "", "", fmt.Errorf("%w: global owner id must be 0", ErrSequenceInvalid)
		}
		return kind, ownerType, nil
	}
	if ownerID <= 0 {
		return "", "", fmt.Errorf("%w: owner id", ErrSequenceInvalid)
	}
	return kind, ownerType, nil
}

func parseKind(raw string) (sequenceitem.Kind, error) {
	kind := sequenceitem.Kind(raw)
	if err := sequenceitem.KindValidator(kind); err != nil {
		return "", fmt.Errorf("%w: kind", ErrSequenceInvalid)
	}
	return kind, nil
}

func parseOwnerType(raw string) (sequenceitem.OwnerType, error) {
	ownerType := sequenceitem.OwnerType(raw)
	if err := sequenceitem.OwnerTypeValidator(ownerType); err != nil {
		return "", fmt.Errorf("%w: owner type", ErrSequenceInvalid)
	}
	return ownerType, nil
}

func parseItemType(raw string) (sequenceitem.ItemType, error) {
	itemType := sequenceitem.ItemType(raw)
	if err := sequenceitem.ItemTypeValidator(itemType); err != nil {
		return "", fmt.Errorf("%w: item type", ErrSequenceInvalid)
	}
	return itemType, nil
}
