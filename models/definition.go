package models

type DefinitionFull struct {
	ID               int                    `json:"id"`
	Name             string                 `json:"name"`
	Value            string                 `json:"value"`
	Tags             []string               `json:"tags"`
	Notes            string                 `json:"notes"`
	Tasks            []int                  `json:"tasks"`
	Questions        []int                  `json:"questions"`
	Problems         []int                  `json:"problems"`
	Stories          []int                  `json:"stories"`
	Epics            []int                  `json:"epics"`
	Actions          []int                  `json:"actions"`
	Definitions      []int                  `json:"definitions"`
	KnowledgeBits    []int                  `json:"knowledgeBits"`
	ParentContainers []ContainerDescription `json:"parentContainers"`
	KnowledgeNodes   []int                  `json:"knowledgeNodes"`
}

type DefinitionShort struct {
	Name  string   `json:"name" example:"absolute value"`
	Value string   `json:"value" example:"\\lvert \\rvert"`
	Tags  []string `json:"tags" example:"math,symbols"`
	Notes string   `json:"notes" example:""`
}

type DefinitionPartial struct {
	ID    int       `json:"id"`
	Name  *string   `json:"name"`
	Value *string   `json:"value"`
	Tags  *[]string `json:"tags"`
	Notes *string   `json:"notes"`
}

type NewDefinitionRequest struct {
	Definition DefinitionShort     `json:"definition"`
	Parent     *ContainerDescription `json:"parent,omitempty"`
}
