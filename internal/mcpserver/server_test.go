package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/event-modeling-hcl/eventmodeling-hcl/internal/app"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const fixture = "../../testdata/mcp/library"

// connect starts a server for path and returns a connected client session.
func connect(t *testing.T, path string) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := New(path, app.Valid, "test").Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// call runs one tool and returns its text and whether it is a tool error.
func call(t *testing.T, session *mcp.ClientSession, tool string, arguments map[string]any) (string, bool) {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s: protocol error: %v", tool, err)
	}
	if len(result.Content) != 1 {
		t.Fatalf("%s: got %d content blocks, want 1", tool, len(result.Content))
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("%s: content is %T, want text", tool, result.Content[0])
	}
	return text.Text, result.IsError
}

// callJSON runs one tool that must succeed and decodes its answer into out.
func callJSON(t *testing.T, session *mcp.ClientSession, tool string, arguments map[string]any, out any) string {
	t.Helper()
	text, isError := call(t, session, tool, arguments)
	if isError {
		t.Fatalf("%s(%v): tool error: %s", tool, arguments, text)
	}
	if err := json.Unmarshal([]byte(text), out); err != nil {
		t.Fatalf("%s: decode %q: %v", tool, text, err)
	}
	return text
}

type indexAnswer struct {
	DiagnosticsCount int `json:"diagnostics_count"`
	Slices           []struct {
		ID             string `json:"id"`
		Kind           string `json:"kind"`
		Title          string `json:"title"`
		BoundedContext string `json:"bounded_context"`
		Chapter        string `json:"chapter"`
	} `json:"slices"`
}

func (a indexAnswer) ids() []string {
	ids := make([]string, len(a.Slices))
	for index, slice := range a.Slices {
		ids[index] = slice.ID
	}
	return ids
}

func TestTools(t *testing.T) {
	session := connect(t, fixture)

	t.Run("tools are listed read-only", func(t *testing.T) {
		result, err := session.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, tool := range result.Tools {
			names = append(names, tool.Name)
			if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
				t.Errorf("%s is not annotated read-only", tool.Name)
			}
		}
		slices.Sort(names)
		want := []string{"em_chapter", "em_event", "em_impact", "em_index", "em_scenarios", "em_search", "em_slice"}
		if !slices.Equal(names, want) {
			t.Errorf("tools = %v, want %v", names, want)
		}
	})

	t.Run("em_index", func(t *testing.T) {
		tests := []struct {
			name      string
			arguments map[string]any
			want      []string
		}{
			{"board order", nil, []string{"state_change.add_book", "state_change.borrow_book", "state_view.current_loans", "automation.send_overdue_notice"}},
			{"context filter", map[string]any{"context": "catalog"}, []string{"state_change.add_book"}},
			{"qualified context filter", map[string]any{"context": "bounded_context.lending"}, []string{"state_change.borrow_book", "state_view.current_loans", "automation.send_overdue_notice"}},
			{"chapter filter", map[string]any{"chapter": "chapter.shelving"}, []string{"state_change.add_book"}},
			{"kind filter", map[string]any{"kind": "automation"}, []string{"automation.send_overdue_notice"}},
			{"no match", map[string]any{"context": "lending", "kind": "state_view", "chapter": "shelving"}, []string{}},
		}
		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				var answer indexAnswer
				callJSON(t, session, "em_index", test.arguments, &answer)
				if got := answer.ids(); !slices.Equal(got, test.want) {
					t.Errorf("slices = %v, want %v", got, test.want)
				}
				if answer.DiagnosticsCount != 1 {
					t.Errorf("diagnostics_count = %d, want 1 (EM404 warning)", answer.DiagnosticsCount)
				}
			})
		}
		var answer indexAnswer
		callJSON(t, session, "em_index", map[string]any{"kind": "state_change"}, &answer)
		borrow := answer.Slices[1]
		if borrow.Title != "Borrow Book" || borrow.BoundedContext != "lending" || borrow.Chapter != "lending" || borrow.Kind != "state_change" {
			t.Errorf("borrow_book entry = %+v", borrow)
		}
		if text, isError := call(t, session, "em_index", map[string]any{"kind": "workflow"}); !isError || !strings.Contains(text, "kind must be") {
			t.Errorf("bad kind: error=%v %q", isError, text)
		}
	})

	t.Run("em_slice default", func(t *testing.T) {
		var answer map[string]any
		text := callJSON(t, session, "em_slice", map[string]any{"id": "state_change.borrow_book"}, &answer)
		for _, absent := range []string{"description", "scenarios", "A member borrows", "Lends one book"} {
			if strings.Contains(text, absent) {
				t.Errorf("default answer contains %q: %s", absent, text)
			}
		}
		for _, present := range []string{
			`"id":"screen.borrow_book.loan_desk"`,
			`"to":["event.lending.book_borrowed"]`,
			`"to":["command.borrow_book.borrow_book"]`,
			`{"name":"book_id","type":"UUID","field_type":"field_type.catalog.book_id","id_attribute":true,"example":"5f0c6b1e-2a33-4c6e-9d2f-1d7a9b0e4c11"}`,
			`"field_sources":[{"inputs":["screen.borrow_book.loan_desk.book"],"target":"command.borrow_book.borrow_book.book_id"}`,
			`"events":[{"id":"event.lending.book_borrowed"`,
			`{"name":"due_date","type":"Date","field_type":"field_type.lending.due_date","example":"2026-12-24"}`,
		} {
			if !strings.Contains(text, present) {
				t.Errorf("default answer lacks %s:\n%s", present, text)
			}
		}
	})

	t.Run("em_slice include", func(t *testing.T) {
		var answer struct {
			Description string           `json:"description"`
			Elements    []map[string]any `json:"elements"`
			Events      []any            `json:"events"`
			Scenarios   []any            `json:"scenarios"`
			Sources     []any            `json:"field_sources"`
		}
		callJSON(t, session, "em_slice", map[string]any{"id": "state_change.borrow_book", "include": []string{"description", "scenarios"}}, &answer)
		if answer.Description != "A member borrows a book at the desk." || len(answer.Scenarios) != 2 {
			t.Errorf("description %q, %d scenarios", answer.Description, len(answer.Scenarios))
		}
		if len(answer.Elements) != 1 || answer.Elements[0]["id"] != "command.borrow_book.borrow_book" || answer.Elements[0]["fields"] != nil {
			t.Errorf("without screens and fields, elements = %v", answer.Elements)
		}
		if answer.Events != nil || answer.Sources != nil {
			t.Errorf("events or field sources present without include")
		}
		if text, isError := call(t, session, "em_slice", map[string]any{"id": "state_change.borrow_book", "include": []string{"layout"}}); !isError || !strings.Contains(text, `"layout"`) {
			t.Errorf("bad include: error=%v %q", isError, text)
		}
	})

	t.Run("em_slice other block kinds", func(t *testing.T) {
		tests := []struct {
			id   string
			want string
		}{
			{"workflow.add_book", `"id":"state_change.add_book"`},
			{"field_type.lending.due_date", `{"name":"due_date","type":"Date","field_type":"field_type.lending.due_date","example":"2026-12-24"}`},
			{"event.catalog.book_added", `"emitted_by":["state_change.add_book"]`},
			{"aggregate.lending.loan", `{"id":"loan","title":"Loan"}`},
			{"bounded_context.lending", `"events":["event.lending.book_borrowed","event.lending.overdue_notice_sent"]`},
			{"actor.librarian", `{"auth_required":true,"id":"librarian","title":"Librarian"}`},
			{"chapter.lending", `"workflows":["workflow.borrow_book","workflow.current_loans","workflow.send_overdue_notice"]`},
			{"command.borrow_book.borrow_book", `"slice":"state_change.borrow_book"`},
			{"processor.send_overdue_notice.overdue_reminder", `"to":["command.send_overdue_notice.send_notice"]`},
			{"scenario.borrow_book.lent_book_is_refused", `"error":"The book is already on loan."`},
			{"board", `"board":["add_book","borrow_book","current_loans","send_overdue_notice"]`},
		}
		for _, test := range tests {
			t.Run(test.id, func(t *testing.T) {
				text, isError := call(t, session, "em_slice", map[string]any{"id": test.id})
				if isError || !strings.Contains(text, test.want) {
					t.Errorf("error=%v, answer lacks %s:\n%s", isError, test.want, text)
				}
			})
		}
		text, isError := call(t, session, "em_slice", map[string]any{"id": "state_view.borrow_book"})
		if !isError || !strings.Contains(text, "did you mean state_change.borrow_book") {
			t.Errorf("unknown id: error=%v %q", isError, text)
		}
	})

	t.Run("em_scenarios", func(t *testing.T) {
		var answer struct {
			Slice     string `json:"slice"`
			Scenarios []struct {
				ID    string `json:"id"`
				Case  string `json:"case"`
				Steps []struct {
					Kind     string          `json:"kind"`
					Target   string          `json:"target"`
					Ref      string          `json:"ref"`
					Error    string          `json:"error"`
					Examples json.RawMessage `json:"examples"`
				} `json:"steps"`
			} `json:"scenarios"`
		}
		callJSON(t, session, "em_scenarios", map[string]any{"slice": "state_change.borrow_book"}, &answer)
		if answer.Slice != "state_change.borrow_book" || len(answer.Scenarios) != 2 {
			t.Fatalf("answer = %+v", answer)
		}
		lent := answer.Scenarios[0]
		if lent.ID != "scenario.borrow_book.book_is_lent" || lent.Steps[1].Ref != "command.borrow_book.borrow_book" || !strings.Contains(string(lent.Steps[1].Examples), `"member_id":"0b1d2c3e`) {
			t.Errorf("happy path = %+v", lent)
		}
		refused := answer.Scenarios[1]
		last := refused.Steps[len(refused.Steps)-1]
		if refused.Case != "state_violation" || last.Kind != "then" || last.Target != "error" || last.Error != "The book is already on loan." {
			t.Errorf("rejection = %+v", refused)
		}
		var empty struct {
			Scenarios []any `json:"scenarios"`
		}
		callJSON(t, session, "em_scenarios", map[string]any{"slice": "automation.send_overdue_notice"}, &empty)
		if empty.Scenarios == nil || len(empty.Scenarios) != 0 {
			t.Errorf("slice without scenarios = %v, want []", empty.Scenarios)
		}
	})

	t.Run("em_event", func(t *testing.T) {
		var answer struct {
			BoundedContext string   `json:"bounded_context"`
			Aggregate      string   `json:"aggregate"`
			EmittedBy      []string `json:"emitted_by"`
			ReadBy         []string `json:"read_by"`
			Fields         []struct {
				Name      string `json:"name"`
				Type      string `json:"type"`
				FieldType string `json:"field_type"`
			} `json:"fields"`
		}
		callJSON(t, session, "em_event", map[string]any{"id": "event.lending.book_borrowed"}, &answer)
		if !slices.Equal(answer.EmittedBy, []string{"state_change.borrow_book"}) {
			t.Errorf("emitted_by = %v", answer.EmittedBy)
		}
		if !slices.Equal(answer.ReadBy, []string{"state_view.current_loans", "automation.send_overdue_notice"}) {
			t.Errorf("read_by = %v", answer.ReadBy)
		}
		if answer.BoundedContext != "lending" || answer.Aggregate != "aggregate.lending.loan" {
			t.Errorf("context %q aggregate %q", answer.BoundedContext, answer.Aggregate)
		}
		if len(answer.Fields) != 3 || answer.Fields[1].FieldType != "field_type.lending.member_id" || answer.Fields[1].Type != "UUID" {
			t.Errorf("fields = %+v", answer.Fields)
		}
	})

	t.Run("em_impact", func(t *testing.T) {
		type impactAnswer struct {
			Slices       []string `json:"slices"`
			Scenarios    []string `json:"scenarios"`
			Screens      []string `json:"screens"`
			FieldSources []struct {
				Slice  string `json:"slice"`
				Target string `json:"target"`
			} `json:"field_sources"`
		}
		var event impactAnswer
		callJSON(t, session, "em_impact", map[string]any{"event": "event.lending.book_borrowed"}, &event)
		if !slices.Equal(event.Slices, []string{"state_change.borrow_book", "state_view.current_loans", "automation.send_overdue_notice"}) {
			t.Errorf("event slices = %v", event.Slices)
		}
		if !slices.Equal(event.Scenarios, []string{"scenario.borrow_book.book_is_lent", "scenario.borrow_book.lent_book_is_refused"}) {
			t.Errorf("event scenarios = %v", event.Scenarios)
		}
		if !slices.Equal(event.Screens, []string{"screen.borrow_book.loan_desk", "screen.current_loans.loans_board"}) {
			t.Errorf("event screens = %v", event.Screens)
		}
		if len(event.FieldSources) != 1 || event.FieldSources[0].Target != "event.lending.book_borrowed.book_id" {
			t.Errorf("event field sources = %+v", event.FieldSources)
		}

		var fieldType impactAnswer
		callJSON(t, session, "em_impact", map[string]any{"field": "field_type.catalog.book_id"}, &fieldType)
		if !slices.Equal(fieldType.Slices, []string{"state_change.add_book", "state_change.borrow_book", "state_view.current_loans", "automation.send_overdue_notice"}) {
			t.Errorf("field type slices = %v", fieldType.Slices)
		}
		if !slices.Equal(fieldType.Screens, []string{"screen.borrow_book.loan_desk"}) {
			t.Errorf("field type screens = %v", fieldType.Screens)
		}
		if len(fieldType.FieldSources) != 2 {
			t.Errorf("field type field sources = %+v", fieldType.FieldSources)
		}

		var field impactAnswer
		callJSON(t, session, "em_impact", map[string]any{"field": "command.borrow_book.borrow_book.book_id"}, &field)
		if !slices.Equal(field.Slices, []string{"state_change.borrow_book"}) || len(field.FieldSources) != 2 {
			t.Errorf("element field impact = %+v", field)
		}

		for _, arguments := range []map[string]any{
			{},
			{"event": "event.lending.book_borrowed", "field": "field_type.catalog.book_id"},
			{"event": "event.lending.book_lost"},
			{"field": "event.lending.book_borrowed.colour"},
		} {
			if text, isError := call(t, session, "em_impact", arguments); !isError {
				t.Errorf("em_impact(%v) = %s, want a tool error", arguments, text)
			}
		}
	})

	t.Run("em_chapter", func(t *testing.T) {
		var answer indexAnswer
		callJSON(t, session, "em_chapter", map[string]any{"id": "lending"}, &answer)
		want := []string{"state_change.borrow_book", "state_view.current_loans", "automation.send_overdue_notice"}
		if got := answer.ids(); !slices.Equal(got, want) {
			t.Errorf("chapter slices = %v, want board order %v", got, want)
		}
		if _, isError := call(t, session, "em_chapter", map[string]any{"id": "returns"}); !isError {
			t.Error("unknown chapter is not an error")
		}
	})

	t.Run("em_search", func(t *testing.T) {
		var answer struct {
			Hits []struct {
				ID string `json:"id"`
			} `json:"hits"`
			Truncated bool `json:"truncated"`
		}
		callJSON(t, session, "em_search", map[string]any{"text": "BORROW"}, &answer)
		var ids []string
		for _, hit := range answer.Hits {
			ids = append(ids, hit.ID)
		}
		want := []string{"state_change.borrow_book", "command.borrow_book.borrow_book", "event.lending.book_borrowed"}
		if !slices.Equal(ids, want) || answer.Truncated {
			t.Errorf("hits = %v truncated=%v, want %v", ids, answer.Truncated, want)
		}
		if _, isError := call(t, session, "em_search", map[string]any{"text": " "}); !isError {
			t.Error("empty search is not an error")
		}
	})
}

// copyFixture copies the library fixture into a temporary folder.
func copyFixture(t *testing.T) string {
	t.Helper()
	folder := t.TempDir()
	entries, err := os.ReadDir(fixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		source, err := os.ReadFile(filepath.Join(fixture, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, entry.Name()), source, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return folder
}

// rewrite replaces old with replacement in file and moves its modification
// time forward, so that the change is visible even on a coarse clock.
func rewrite(t *testing.T, file, old, replacement string, tick int) {
	t.Helper()
	source, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), old) {
		t.Fatalf("%s does not contain %q", file, old)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(string(source), old, replacement, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Duration(tick) * time.Hour)
	if err := os.Chtimes(file, future, future); err != nil {
		t.Fatal(err)
	}
}

func TestReload(t *testing.T) {
	folder := copyFixture(t)
	session := connect(t, folder)
	borrow := filepath.Join(folder, "11-borrow-book.em.hcl")

	title := func() string {
		var answer struct {
			Title string `json:"title"`
		}
		callJSON(t, session, "em_slice", map[string]any{"id": "state_change.borrow_book"}, &answer)
		return answer.Title
	}
	if got := title(); got != "Borrow Book" {
		t.Fatalf("title = %q", got)
	}

	rewrite(t, borrow, `title       = "Borrow Book"`, `title       = "Lend Book"`, 1)
	if got := title(); got != "Lend Book" {
		t.Errorf("after edit, title = %q, want Lend Book", got)
	}

	rewrite(t, borrow, `owner       = bounded_context.lending`, `owner       = bounded_context.lending {`, 2)
	text, isError := call(t, session, "em_index", nil)
	if !isError || !regexp.MustCompile(`11-borrow-book\.em\.hcl:\d+:\d+: Error`).MatchString(text) {
		t.Errorf("syntax error answer: error=%v %q, want file:line:col", isError, text)
	}

	rewrite(t, borrow, `owner       = bounded_context.lending {`, `owner       = bounded_context.lending`, 3)
	if got := title(); got != "Lend Book" {
		t.Errorf("after fix, title = %q", got)
	}

	extra := filepath.Join(folder, "14-return-book.em.hcl")
	if err := os.WriteFile(extra, []byte("state_view \"returns\" {\n  title = \"Returns\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var index indexAnswer
	callJSON(t, session, "em_index", nil, &index)
	if !slices.Contains(index.ids(), "state_view.returns") {
		t.Errorf("new member file not loaded: %v", index.ids())
	}
}

func TestLoaderBuildsOnlyOnChange(t *testing.T) {
	models := newLoader(copyFixture(t), app.Valid)
	for range 3 {
		if _, err := models.load(); err != nil {
			t.Fatal(err)
		}
	}
	if models.builds != 1 {
		t.Errorf("builds = %d after three unchanged loads, want 1", models.builds)
	}
}

func TestCoreErrorsAreToolErrors(t *testing.T) {
	session := connect(t, "../../testdata/invalid/dangling-reference.em.hcl")
	text, isError := call(t, session, "em_index", nil)
	if !isError || !regexp.MustCompile(`dangling-reference\.em\.hcl:\d+:\d+: Error EM\d+`).MatchString(text) {
		t.Errorf("error=%v %q", isError, text)
	}
	session = connect(t, "../../testdata/invalid/malformed-syntax.em.hcl")
	if text, isError := call(t, session, "em_slice", map[string]any{"id": "board"}); !isError || !strings.Contains(text, "malformed-syntax.em.hcl:") {
		t.Errorf("error=%v %q", isError, text)
	}
}
