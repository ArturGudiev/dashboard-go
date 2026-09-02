package models

type KnowledgeBitFull struct {
	ID               int                    `json:"id"`
	Name             string                 `json:"name"`
	Value            string                 `json:"value"`
	Tags             []string               `json:"tags"`
	Notes            string                 `json:"notes"`
	Extension        string                 `json:"extension"`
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

type KnowledgeBitShort struct {
	Name      string   `json:"name"`
	Value     string   `json:"value"`
	Tags      []string `json:"tags"`
	Notes     string   `json:"notes"`
	Extension string   `json:"extension"`
}

type KnowledgeBitPartial struct {
	ID        int       `json:"id"`
	Name      *string   `json:"name"`
	Value     *string   `json:"value"`
	Tags      *[]string `json:"tags"`
	Notes     *string   `json:"notes"`
	Extension *string   `json:"extension"`
}

type NewKnowledgeBitRequest struct {
	KnowledgeBit KnowledgeBitShort     `json:"knowledgeBit"`
	Parent       *ContainerDescription `json:"parent,omitempty"`
}
