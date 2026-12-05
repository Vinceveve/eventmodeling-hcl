package query

import (
	"fmt"
	"testing"

	"github.com/event-modeling-hcl/eventmodeling-hcl/internal/model"
)

func TestSearchStopsAtTwentyHits(t *testing.T) {
	m := &model.Model{}
	for index := range 25 {
		m.Workflows = append(m.Workflows, model.Workflow{Kind: model.StateView, ID: fmt.Sprintf("view_%02d", index), Title: "Loan view"})
	}
	result, err := New(m, 0).Search("loan")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hits) != maxSearchResults || !result.Truncated {
		t.Errorf("%d hits, truncated=%v; want %d and true", len(result.Hits), result.Truncated, maxSearchResults)
	}
	if result.Hits[0].ID != "state_view.view_00" {
		t.Errorf("first hit = %q", result.Hits[0].ID)
	}
}

func TestQualify(t *testing.T) {
	tests := []struct{ reference, want string }{
		{"command.borrow", "command.lend.borrow"},
		{"screen.desk", "screen.lend.desk"},
		{"event.lending.book_borrowed", "event.lending.book_borrowed"},
		{"aggregate.loan", "aggregate.loan"},
		{"", ""},
	}
	for _, test := range tests {
		if got := qualify(test.reference, "lend"); got != test.want {
			t.Errorf("qualify(%q) = %q, want %q", test.reference, got, test.want)
		}
	}
}

func TestFieldTypeResolutionStopsOnCycle(t *testing.T) {
	m := &model.Model{Contexts: []model.Context{{ID: "c", FieldTypes: []model.FieldType{{
		ID: "node", Type: "Custom", Fields: []model.Field{{Name: "child", Type: "field_type.node"}},
	}}}}}
	q := New(m, 0)
	field := q.resolveField(model.Field{Name: "root", Type: "field_type.c.node"}, 0)
	depth := 0
	for len(field.Fields) > 0 {
		field = field.Fields[0]
		depth++
	}
	if depth == 0 || depth > maxFieldDepth+1 {
		t.Errorf("resolution depth = %d", depth)
	}
}
