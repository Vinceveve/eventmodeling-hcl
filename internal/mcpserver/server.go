// Package mcpserver serves one Event Modeling model to coding agents over the
// Model Context Protocol. It is a read-only runtime adapter: the tools answer
// questions through internal/query and never write the model.
//
// The model is loaded through internal/app, so a file and a folder model
// follow the same rules as every other command. Before each tool call the
// server checks the modification time and size of the model files and
// rebuilds the model when one changed.
package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/event-modeling-hcl/eventmodeling-hcl/internal/app"
	"github.com/event-modeling-hcl/eventmodeling-hcl/internal/query"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Run serves the model at path over standard input and output until ctx ends
// or the client disconnects.
func Run(ctx context.Context, path string, profile app.Profile, toolVersion string) error {
	return New(path, profile, toolVersion).Run(ctx, &mcp.StdioTransport{})
}

// New returns a server with the seven read-only tools for the model at path.
func New(path string, profile app.Profile, toolVersion string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "emhcl", Version: toolVersion}, &mcp.ServerOptions{
		Instructions: "Read-only access to one Event Modeling HCL model. Start with em_index, then " +
			"em_slice for the slice you implement and em_scenarios for its Given/When/Then. " +
			"IDs are block names: state_change.<id>, event.<context>.<id>, field_type.<context>.<id>, " +
			"command.<workflow>.<id>, scenario.<workflow>.<id>.",
	})
	models := newLoader(path, profile)
	add(server, models, "em_index",
		"List the slices (state_change, state_view, automation) in board order with id, kind, title, bounded_context, chapter, and the model's diagnostics_count. Filters are optional.",
		func(q *query.Query, input indexInput) (any, error) {
			return q.Index(query.IndexFilter{Context: input.Context, Chapter: input.Chapter, Kind: input.Kind})
		})
	add(server, models, "em_slice",
		"Return one block by id with field types resolved (type, cardinality, example). For a slice the default include is fields, screens, field_sources: no description and no scenarios. Any block id works: event.<ctx>.<id>, field_type.<ctx>.<id>, command.<workflow>.<id>, bounded_context.<id>, actor.<id>, board, ...",
		func(q *query.Query, input sliceInput) (any, error) {
			include, err := query.ParseInclude(input.Include)
			if err != nil {
				return nil, err
			}
			return q.Lookup(input.ID, include)
		})
	add(server, models, "em_scenarios",
		"Return only the Given/When/Then scenarios of one slice, with examples, resolved fields, and the error of a rejection step.",
		func(q *query.Query, input scenariosInput) (any, error) {
			return q.Scenarios(input.Slice)
		})
	add(server, models, "em_event",
		"Return one event (event.<context>.<id>) with resolved fields, the slices that emit it, and the slices that read it.",
		func(q *query.Query, input eventInput) (any, error) {
			return q.Event(input.ID)
		})
	add(server, models, "em_impact",
		"List the slices, scenarios, screens, and field_sources that a change touches. Give exactly one of event (event.<context>.<id>) or field (field_type.<context>.<id>, or <event or element id>.<field path>).",
		func(q *query.Query, input impactInput) (any, error) {
			switch {
			case input.Event != "" && input.Field != "":
				return nil, errors.New("give event or field, not both")
			case input.Event != "":
				return q.ImpactOfEvent(input.Event)
			case input.Field != "":
				return q.ImpactOfField(input.Field)
			}
			return nil, errors.New("give event or field")
		})
	add(server, models, "em_chapter",
		"Return the slices of one chapter in board order.",
		func(q *query.Query, input chapterInput) (any, error) {
			return q.Chapter(input.ID)
		})
	add(server, models, "em_search",
		"Find up to 20 block ids whose title or description contains the text, ignoring case.",
		func(q *query.Query, input searchInput) (any, error) {
			return q.Search(input.Text)
		})
	return server
}

type indexInput struct {
	Context string `json:"context,omitempty" jsonschema:"bounded context id, bare or bounded_context.<id>"`
	Chapter string `json:"chapter,omitempty" jsonschema:"chapter id, bare or chapter.<id>"`
	Kind    string `json:"kind,omitempty" jsonschema:"state_change, state_view, or automation"`
}

type sliceInput struct {
	ID      string   `json:"id" jsonschema:"block id, for example state_change.register_pet"`
	Include []string `json:"include,omitempty" jsonschema:"parts to return for a slice: description, fields, scenarios, screens, field_sources; default fields, screens, field_sources"`
}

type scenariosInput struct {
	Slice string `json:"slice" jsonschema:"slice id, for example state_change.register_pet"`
}

type eventInput struct {
	ID string `json:"id" jsonschema:"event id, event.<context>.<id>"`
}

type impactInput struct {
	Event string `json:"event,omitempty" jsonschema:"event id, event.<context>.<id>"`
	Field string `json:"field,omitempty" jsonschema:"field_type.<context>.<id>, or <event or element id>.<field path>"`
}

type chapterInput struct {
	ID string `json:"id" jsonschema:"chapter id, bare or chapter.<id>"`
}

type searchInput struct {
	Text string `json:"text" jsonschema:"text to find in titles and descriptions"`
}

// add registers one read-only tool. The handler runs on the current model and
// its answer goes back as one compact JSON text block. A load error or a
// handler error becomes a tool error result.
func add[In any](server *mcp.Server, models *loader, name, description string, handle func(*query.Query, In) (any, error)) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: new(bool)}
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description, Annotations: readOnly},
		func(_ context.Context, _ *mcp.CallToolRequest, input In) (*mcp.CallToolResult, any, error) {
			q, err := models.load()
			if err != nil {
				return nil, nil, err
			}
			answer, err := handle(q, input)
			if err != nil {
				return nil, nil, err
			}
			var encoded strings.Builder
			encoder := json.NewEncoder(&encoded)
			encoder.SetEscapeHTML(false)
			if err := encoder.Encode(answer); err != nil {
				return nil, nil, err
			}
			text := strings.TrimSuffix(encoded.String(), "\n")
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
		})
}
