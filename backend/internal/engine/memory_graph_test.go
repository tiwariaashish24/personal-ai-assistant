package engine

import (
	"context"
	"testing"
)

func TestMemoryGraphPersistenceDedupTraversalAndDelete(t *testing.T) {
	store, err := OpenAgentTaskStore("file:memory-graph-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	graph := NewMemoryGraphStore(store.db)
	ctx := context.Background()
	a, err := graph.UpsertNode(ctx, MemoryNode{Name: "LISA", Category: "project", Description: "Assistant", Confidence: .95, Importance: .9})
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := graph.UpsertNode(ctx, MemoryNode{Name: "LISA", Category: "project", Description: "Updated assistant", Confidence: .98, Importance: .8})
	if err != nil {
		t.Fatal(err)
	}
	if duplicate.ID != a.ID || duplicate.Description != "Updated assistant" {
		t.Fatalf("duplicate was not merged: %+v %+v", a, duplicate)
	}
	goNode, err := graph.UpsertNode(ctx, MemoryNode{Name: "Go", Category: "technology", Confidence: .9, Importance: .7})
	if err != nil {
		t.Fatal(err)
	}
	e, err := graph.AddEdge(ctx, MemoryEdge{Source: a.ID, Target: goNode.ID, Relationship: "BUILT_WITH", Bidirectional: true, Confidence: .9})
	if err != nil {
		t.Fatal(err)
	}
	near, err := graph.Related(ctx, a.ID, 2, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(near.Nodes) != 2 || len(near.Edges) != 1 {
		t.Fatalf("unexpected neighborhood: %+v", near)
	}
	if err := graph.DeleteEdge(ctx, e.ID); err != nil {
		t.Fatal(err)
	}
	near, err = graph.Related(ctx, a.ID, 2, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(near.Edges) != 0 {
		t.Fatalf("edge remains after deletion: %+v", near.Edges)
	}
	if err := graph.DeleteNode(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	all, err := graph.Graph(ctx, "", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Nodes) != 1 {
		t.Fatalf("node delete failed: %+v", all.Nodes)
	}
}
