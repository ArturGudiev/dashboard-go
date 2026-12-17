package services

import "testing"

func TestBuildTaskSetReportTreeGroupsSharedParent(t *testing.T) {
	tree := buildTaskSetReportTree("Morning", []reportLeaf{
		{Parents: []string{"Epic-1 A"}, Line: "10:00 --- one"},
		{Parents: []string{"Epic-1 A"}, Line: "10:05 --- two"},
		{Parents: nil, Line: "10:10 --- loose"},
	})
	if tree.Name != "Morning" || tree.Depth != 0 {
		t.Fatalf("root = %+v", tree)
	}
	if len(tree.Children) != 2 {
		t.Fatalf("children = %d, want 2", len(tree.Children))
	}
	epic := tree.Children[0]
	if epic.Name != "Epic-1 A" || len(epic.Children) != 2 {
		t.Fatalf("epic = %+v", epic)
	}
	if epic.Children[0].Name != "10:00 --- one" || epic.Children[1].Name != "10:05 --- two" {
		t.Fatalf("epic children = %+v", epic.Children)
	}
	if tree.Children[1].Name != "10:10 --- loose" || len(tree.Children[1].Children) != 0 {
		t.Fatalf("loose task = %+v", tree.Children[1])
	}
}
