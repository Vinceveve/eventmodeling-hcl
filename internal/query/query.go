// Package query answers read-only questions about one canonical model: which
// slices exist, what one block contains with its field types resolved, which
// scenarios a slice states, and what a change to an event or a field touches.
//
// It reads only a *model.Model. It does no parsing, no validation, and no I/O.
// Every answer names blocks with stable IDs built from block labels:
//
//   - workflows: <kind>.<id>, for example state_change.register_pet
//   - catalog items: actor.<id>, bounded_context.<id>, chapter.<id>, ...
//   - context members: event.<context>.<id>, field_type.<context>.<id>,
//     aggregate.<context>.<id>
//   - workflow children: <kind>.<workflow>.<id>, for example
//     command.register_pet.register_pet_command or
//     scenario.register_pet.register_pet_specification
package query

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/event-modeling-hcl/eventmodeling-hcl/internal/model"
	sourcepkg "github.com/event-modeling-hcl/eventmodeling-hcl/internal/source"
)

// Include parts of a slice answer.
const (
	IncludeDescription  = "description"
	IncludeFields       = "fields"
	IncludeScenarios    = "scenarios"
	IncludeScreens      = "screens"
	IncludeFieldSources = "field_sources"
)

// DefaultInclude is the part list of a slice answer when the caller names
// none: everything except descriptions and scenarios.
var DefaultInclude = []string{IncludeFields, IncludeScreens, IncludeFieldSources}

var includeParts = []string{IncludeDescription, IncludeFields, IncludeScenarios, IncludeScreens, IncludeFieldSources}

// maxSearchResults bounds the answer of Search.
const maxSearchResults = 20

// maxFieldDepth bounds field type resolution, so that a field type that
// reaches itself through subfields cannot loop.
const maxFieldDepth = 16

var elementKinds = []string{
	string(model.Command), string(model.ReadModel), string(model.Screen),
	string(model.Processor), string(model.ScreenImage), string(model.Table),
}

// Query holds the lookup tables of one model. Build it with New. A Query is
// immutable and safe for concurrent use.
type Query struct {
	model            *model.Model
	diagnosticsCount int
	workflows        map[string]*model.Workflow
	chapterOf        map[string]string
	contexts         map[string]*model.Context
	events           map[string]eventEntry
	fieldTypes       map[string]*model.FieldType
	aggregates       map[string]*model.Aggregate
	elements         map[string]elementEntry
	carriers         map[string][]model.Field
	subfields        map[string][]model.Field
}

type eventEntry struct {
	context *model.Context
	event   *model.Event
	fields  []model.Field
}

type elementEntry struct {
	workflow *model.Workflow
	element  *model.Element
}

// New indexes m. diagnosticsCount is the number of validation diagnostics
// that the model was built with; Index reports it.
func New(m *model.Model, diagnosticsCount int) *Query {
	q := &Query{
		model:            m,
		diagnosticsCount: diagnosticsCount,
		workflows:        map[string]*model.Workflow{},
		chapterOf:        map[string]string{},
		contexts:         map[string]*model.Context{},
		events:           map[string]eventEntry{},
		fieldTypes:       map[string]*model.FieldType{},
		aggregates:       map[string]*model.Aggregate{},
		elements:         map[string]elementEntry{},
		carriers:         map[string][]model.Field{},
		subfields:        map[string][]model.Field{},
	}
	for index := range m.Workflows {
		workflow := &m.Workflows[index]
		q.workflows[workflow.ID] = workflow
		for elementIndex := range workflow.Elements {
			element := &workflow.Elements[elementIndex]
			id := elementID(workflow.ID, element)
			q.elements[id] = elementEntry{workflow: workflow, element: element}
			q.carriers[id] = element.Fields
		}
	}
	for _, chapter := range m.Chapters {
		for _, reference := range chapter.Workflows {
			q.chapterOf[strings.TrimPrefix(reference, "workflow.")] = chapter.ID
		}
	}
	for index := range m.Contexts {
		context := &m.Contexts[index]
		q.contexts[context.ID] = context
		for eventIndex := range context.Events {
			event := &context.Events[eventIndex]
			id := "event." + context.ID + "." + event.ID
			fields := canonicalFields(event.Fields, context.ID)
			q.events[id] = eventEntry{context: context, event: event, fields: fields}
			q.carriers[id] = fields
		}
		for typeIndex := range context.FieldTypes {
			fieldType := &context.FieldTypes[typeIndex]
			id := "field_type." + context.ID + "." + fieldType.ID
			q.fieldTypes[id] = fieldType
			q.subfields[id] = canonicalFields(fieldType.Fields, context.ID)
		}
		for aggregateIndex := range context.Aggregates {
			aggregate := &context.Aggregates[aggregateIndex]
			q.aggregates["aggregate."+context.ID+"."+aggregate.ID] = aggregate
		}
	}
	return q
}

// canonicalFields copies fields with every context-local field_type
// reference (field_type.<id>) expanded to field_type.<context>.<id>. The
// canonical model keeps the source spelling of field blocks inside a context.
func canonicalFields(fields []model.Field, contextID string) []model.Field {
	if len(fields) == 0 {
		return nil
	}
	canonical := make([]model.Field, len(fields))
	for index, field := range fields {
		field.Type = sourcepkg.CanonicalFieldTypeReference(contextID, field.Type)
		field.Fields = canonicalFields(field.Fields, contextID)
		canonical[index] = field
	}
	return canonical
}

// canonicalAggregate expands a context-local aggregate reference
// (aggregate.<id>) to aggregate.<context>.<id>.
func canonicalAggregate(contextID, reference string) string {
	if name, ok := strings.CutPrefix(reference, "aggregate."); ok && !strings.Contains(name, ".") {
		return "aggregate." + contextID + "." + name
	}
	return reference
}

func elementID(workflowID string, element *model.Element) string {
	return string(element.Kind) + "." + workflowID + "." + element.ID
}

func workflowID(workflow *model.Workflow) string {
	return string(workflow.Kind) + "." + workflow.ID
}

// qualify turns a reference written inside workflow into a stable ID: a
// two-part element reference gains the workflow ID. Other references are
// already global.
func qualify(reference, workflow string) string {
	kind, rest, found := strings.Cut(reference, ".")
	if found && !strings.Contains(rest, ".") && slices.Contains(elementKinds, kind) {
		return kind + "." + workflow + "." + rest
	}
	return reference
}

func qualifyAll(references []string, workflow string) []string {
	if len(references) == 0 {
		return nil
	}
	qualified := make([]string, len(references))
	for index, reference := range references {
		qualified[index] = qualify(reference, workflow)
	}
	return qualified
}

// --- em_index ---------------------------------------------------------------

// IndexFilter narrows Index. Empty fields match every slice. Context and
// Chapter accept a bare ID or the qualified bounded_context.<id> or
// chapter.<id>; Kind is state_change, state_view, or automation.
type IndexFilter struct {
	Context string
	Chapter string
	Kind    string
}

// IndexEntry is one slice of an index.
type IndexEntry struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	Title          string `json:"title,omitempty"`
	BoundedContext string `json:"bounded_context,omitempty"`
	Chapter        string `json:"chapter,omitempty"`
}

// IndexResult lists slices in story order: board workflows first, then
// off-board workflows in ID order.
type IndexResult struct {
	DiagnosticsCount int          `json:"diagnostics_count"`
	Slices           []IndexEntry `json:"slices"`
}

// Index lists the slices that match filter.
func (q *Query) Index(filter IndexFilter) (IndexResult, error) {
	contextFilter := strings.TrimPrefix(filter.Context, "bounded_context.")
	chapterFilter := strings.TrimPrefix(filter.Chapter, "chapter.")
	if filter.Kind != "" && !slices.Contains([]string{string(model.StateChange), string(model.StateView), string(model.Automation)}, filter.Kind) {
		return IndexResult{}, fmt.Errorf("kind must be state_change, state_view, or automation, not %q", filter.Kind)
	}
	result := IndexResult{DiagnosticsCount: q.diagnosticsCount, Slices: []IndexEntry{}}
	for index := range q.model.Workflows {
		workflow := &q.model.Workflows[index]
		if filter.Kind != "" && string(workflow.Kind) != filter.Kind {
			continue
		}
		contexts := q.contextsOf(workflow)
		if contextFilter != "" && !slices.Contains(contexts, contextFilter) {
			continue
		}
		if chapterFilter != "" && q.chapterOf[workflow.ID] != chapterFilter {
			continue
		}
		result.Slices = append(result.Slices, q.indexEntry(workflow))
	}
	return result, nil
}

func (q *Query) indexEntry(workflow *model.Workflow) IndexEntry {
	return IndexEntry{
		ID:             workflowID(workflow),
		Kind:           string(workflow.Kind),
		Title:          workflow.Title,
		BoundedContext: strings.Join(q.contextsOf(workflow), ","),
		Chapter:        q.chapterOf[workflow.ID],
	}
}

// contextsOf returns the owning bounded context of workflow, or, when the
// workflow names none, the contexts of the events that its flow touches, in
// ID order.
func (q *Query) contextsOf(workflow *model.Workflow) []string {
	if owner, ok := strings.CutPrefix(workflow.Owner, "bounded_context."); ok {
		return []string{owner}
	}
	var contexts []string
	for _, event := range q.flowEvents(workflow) {
		parts := strings.Split(event, ".")
		if len(parts) == 3 && !slices.Contains(contexts, parts[1]) {
			contexts = append(contexts, parts[1])
		}
	}
	slices.Sort(contexts)
	return contexts
}

// flowEvents lists the catalog events that the elements of workflow read or
// write, in element order and then from/to order, without repeats.
func (q *Query) flowEvents(workflow *model.Workflow) []string {
	var events []string
	for _, element := range workflow.Elements {
		for _, reference := range slices.Concat(element.From, element.To) {
			if strings.HasPrefix(reference, "event.") && !slices.Contains(events, reference) {
				events = append(events, reference)
			}
		}
	}
	return events
}

// --- field resolution -------------------------------------------------------

// Field is one field with its field type resolved: Type is the base type,
// FieldType names the reusable field_type it came from, and the metadata of
// the field type fills what the field does not state.
type Field struct {
	Name               string          `json:"name"`
	Type               string          `json:"type"`
	FieldType          string          `json:"field_type,omitempty"`
	Cardinality        string          `json:"cardinality,omitempty"`
	Optional           bool            `json:"optional,omitempty"`
	IDAttribute        bool            `json:"id_attribute,omitempty"`
	Generated          bool            `json:"generated,omitempty"`
	TechnicalAttribute bool            `json:"technical_attribute,omitempty"`
	PII                bool            `json:"pii,omitempty"`
	CorrelationKey     bool            `json:"correlation_key,omitempty"`
	DeduplicationKey   bool            `json:"deduplication_key,omitempty"`
	Mapping            string          `json:"mapping,omitempty"`
	Schema             string          `json:"schema,omitempty"`
	Example            json.RawMessage `json:"example,omitempty"`
	Fields             []Field         `json:"fields,omitempty"`
}

func (q *Query) resolveFields(fields []model.Field, depth int) []Field {
	if len(fields) == 0 || depth > maxFieldDepth {
		return nil
	}
	resolved := make([]Field, len(fields))
	for index, field := range fields {
		resolved[index] = q.resolveField(field, depth)
	}
	return resolved
}

func (q *Query) resolveField(field model.Field, depth int) Field {
	resolved := Field{
		Name: field.Name, Type: field.Type, Cardinality: field.Cardinality,
		Optional: field.Optional, IDAttribute: field.IDAttribute, Generated: field.Generated,
		TechnicalAttribute: field.TechnicalAttribute, PII: field.PII,
		CorrelationKey: field.CorrelationKey, DeduplicationKey: field.DeduplicationKey,
		Mapping: field.Mapping, Schema: field.Schema, Example: field.Example,
		Fields: q.resolveFields(field.Fields, depth+1),
	}
	fieldType, ok := q.fieldTypes[field.Type]
	if !ok {
		return resolved
	}
	overridden := func(name string) bool { return slices.Contains(field.Overrides, name) }
	resolved.FieldType = field.Type
	resolved.Type = fieldType.Type
	resolved.Cardinality = cmp.Or(field.Cardinality, fieldType.Cardinality)
	if !overridden("optional") {
		resolved.Optional = fieldType.Optional
	}
	if !overridden("id_attribute") {
		resolved.IDAttribute = fieldType.IDAttribute
	}
	if !overridden("generated") {
		resolved.Generated = fieldType.Generated
	}
	if !overridden("technical_attribute") {
		resolved.TechnicalAttribute = fieldType.TechnicalAttribute
	}
	if !overridden("pii") {
		resolved.PII = fieldType.PII
	}
	if !overridden("mapping") {
		resolved.Mapping = fieldType.Mapping
	}
	if !overridden("schema") {
		resolved.Schema = fieldType.Schema
	}
	if len(resolved.Example) == 0 {
		resolved.Example = fieldType.Example
	}
	if len(resolved.Fields) == 0 {
		resolved.Fields = q.resolveFields(q.subfields[field.Type], depth+1)
	}
	return resolved
}

// fieldTypeOf returns the field_type ID of field, or "".
func (q *Query) fieldTypeOf(field model.Field) string {
	if _, ok := q.fieldTypes[field.Type]; ok {
		return field.Type
	}
	return ""
}

// usesType reports whether any field in fields, at any depth, has the field
// type fieldType.
func usesType(fields []model.Field, fieldType string) bool {
	for _, field := range fields {
		if field.Type == fieldType || usesType(field.Fields, fieldType) {
			return true
		}
	}
	return false
}

// fieldAt returns the field at path inside fields.
func fieldAt(fields []model.Field, path []string) (model.Field, bool) {
	for _, field := range fields {
		if field.Name != path[0] {
			continue
		}
		if len(path) == 1 {
			return field, true
		}
		return fieldAt(field.Fields, path[1:])
	}
	return model.Field{}, false
}

// --- em_slice ---------------------------------------------------------------

// ParseInclude checks parts against the include vocabulary. No part means
// DefaultInclude.
func ParseInclude(parts []string) (map[string]bool, error) {
	if len(parts) == 0 {
		parts = DefaultInclude
	}
	include := map[string]bool{}
	for _, part := range parts {
		if !slices.Contains(includeParts, part) {
			return nil, fmt.Errorf("include part %q is not one of %s", part, strings.Join(includeParts, ", "))
		}
		include[part] = true
	}
	return include, nil
}

// Slice is one workflow with its elements and, on request, its description,
// fields, screens, scenarios, and field sources. Events lists the catalog
// events of its flow with their fields when fields are included.
type Slice struct {
	ID             string        `json:"id"`
	Kind           string        `json:"kind"`
	Title          string        `json:"title,omitempty"`
	Status         string        `json:"status,omitempty"`
	BoundedContext string        `json:"bounded_context,omitempty"`
	Chapter        string        `json:"chapter,omitempty"`
	Description    string        `json:"description,omitempty"`
	Elements       []Element     `json:"elements,omitempty"`
	Events         []EventFields `json:"events,omitempty"`
	Scenarios      []Scenario    `json:"scenarios,omitempty"`
	FieldSources   []FieldSource `json:"field_sources,omitempty"`
}

// Element is one workflow element. From and To are stable IDs.
type Element struct {
	ID                    string   `json:"id"`
	Kind                  string   `json:"kind"`
	Title                 string   `json:"title,omitempty"`
	Description           string   `json:"description,omitempty"`
	Question              string   `json:"question,omitempty"`
	Actor                 string   `json:"actor,omitempty"`
	ScreenKind            string   `json:"screen_kind,omitempty"`
	Aggregate             string   `json:"aggregate,omitempty"`
	AggregateDependencies []string `json:"aggregate_dependencies,omitempty"`
	CreatesAggregate      bool     `json:"creates_aggregate,omitempty"`
	APIEndpoint           string   `json:"api_endpoint,omitempty"`
	Service               string   `json:"service,omitempty"`
	ExternalTrigger       bool     `json:"external_trigger,omitempty"`
	Triggers              []string `json:"triggers,omitempty"`
	URL                   string   `json:"url,omitempty"`
	From                  []string `json:"from,omitempty"`
	To                    []string `json:"to,omitempty"`
	Fields                []Field  `json:"fields,omitempty"`
}

// EventFields is a catalog event of a slice flow with its resolved fields.
type EventFields struct {
	ID     string  `json:"id"`
	Title  string  `json:"title,omitempty"`
	Fields []Field `json:"fields,omitempty"`
}

// FieldSource states where the value of Target comes from. Inputs and Target
// are <element id>.<field path>.
type FieldSource struct {
	Description string   `json:"description,omitempty"`
	Inputs      []string `json:"inputs"`
	Target      string   `json:"target"`
}

// Scenario is one Given/When/Then specification.
type Scenario struct {
	ID           string   `json:"id"`
	Title        string   `json:"title,omitempty"`
	Description  string   `json:"description,omitempty"`
	Case         string   `json:"case,omitempty"`
	EmptyHistory bool     `json:"empty_history,omitempty"`
	Steps        []Step   `json:"steps,omitempty"`
	Comments     []string `json:"comments,omitempty"`
}

// Step is one given, when, or then step. Target is event, command,
// readmodel, processor, or error; Ref is the stable ID of the target block,
// and Error the rejection message of an error step.
type Step struct {
	Kind             string          `json:"kind"`
	Title            string          `json:"title,omitempty"`
	Target           string          `json:"target"`
	Ref              string          `json:"ref,omitempty"`
	Error            string          `json:"error,omitempty"`
	Examples         json.RawMessage `json:"examples,omitempty"`
	ExpectEmptyList  bool            `json:"expect_empty_list,omitempty"`
	ExpectNoDispatch bool            `json:"expect_no_dispatch,omitempty"`
	Fields           []Field         `json:"fields,omitempty"`
}

func (q *Query) workflowByID(id string) (*model.Workflow, bool) {
	kind, name, found := strings.Cut(id, ".")
	if !found {
		return nil, false
	}
	workflow, ok := q.workflows[name]
	if !ok || (kind != "workflow" && kind != string(workflow.Kind)) {
		return nil, false
	}
	return workflow, true
}

func (q *Query) slice(workflow *model.Workflow, include map[string]bool) Slice {
	entry := q.indexEntry(workflow)
	result := Slice{ID: entry.ID, Kind: entry.Kind, Title: workflow.Title, Status: workflow.Status, BoundedContext: entry.BoundedContext, Chapter: entry.Chapter}
	if include[IncludeDescription] {
		result.Description = workflow.Description
	}
	for index := range workflow.Elements {
		element := &workflow.Elements[index]
		if !include[IncludeScreens] && (element.Kind == model.Screen || element.Kind == model.ScreenImage) {
			continue
		}
		result.Elements = append(result.Elements, q.element(workflow.ID, element, include))
	}
	if include[IncludeFields] {
		for _, id := range q.flowEvents(workflow) {
			entry, ok := q.events[id]
			if !ok {
				continue
			}
			result.Events = append(result.Events, EventFields{ID: id, Title: entry.event.Title, Fields: q.resolveFields(entry.fields, 0)})
		}
	}
	if include[IncludeScenarios] {
		result.Scenarios = q.scenarios(workflow, include[IncludeDescription])
	}
	if include[IncludeFieldSources] {
		for _, source := range workflow.FieldSources {
			result.FieldSources = append(result.FieldSources, fieldSource(source, include[IncludeDescription]))
		}
	}
	return result
}

func (q *Query) element(workflow string, element *model.Element, include map[string]bool) Element {
	semantic := element.Semantic
	result := Element{
		ID: elementID(workflow, element), Kind: string(element.Kind), Title: element.Title,
		Question: semantic.Question, Actor: semantic.Actor, ScreenKind: semantic.ScreenKind,
		Aggregate: semantic.Aggregate, AggregateDependencies: semantic.AggregateDependencies,
		CreatesAggregate: semantic.CreatesAggregate, APIEndpoint: semantic.APIEndpoint,
		Service: semantic.Service, ExternalTrigger: semantic.ExternalTrigger, Triggers: semantic.Triggers,
		URL: element.Presentation.URL, From: qualifyAll(element.From, workflow), To: qualifyAll(element.To, workflow),
	}
	if include[IncludeDescription] {
		result.Description = semantic.Description
	}
	if include[IncludeFields] {
		result.Fields = q.resolveFields(element.Fields, 0)
	}
	return result
}

func fieldReference(reference model.FieldReference) string {
	return reference.Element + "." + strings.Join(reference.Path, ".")
}

func fieldSource(source model.FieldSource, description bool) FieldSource {
	result := FieldSource{Inputs: make([]string, len(source.Inputs)), Target: fieldReference(source.Target)}
	for index, input := range source.Inputs {
		result.Inputs[index] = fieldReference(input)
	}
	if description {
		result.Description = source.Description
	}
	return result
}

func (q *Query) scenarios(workflow *model.Workflow, description bool) []Scenario {
	scenarios := make([]Scenario, len(workflow.Scenarios))
	for index, scenario := range workflow.Scenarios {
		scenarios[index] = q.scenario(workflow.ID, scenario, description)
	}
	return scenarios
}

func (q *Query) scenario(workflow string, scenario model.Scenario, description bool) Scenario {
	result := Scenario{ID: "scenario." + workflow + "." + scenario.ID, Title: scenario.Title, Case: scenario.Case, EmptyHistory: scenario.EmptyHistory, Comments: scenario.Comments}
	if description {
		result.Description = scenario.Description
	}
	for _, step := range scenario.Steps {
		result.Steps = append(result.Steps, Step{
			Kind: string(step.Kind), Title: step.Title, Target: step.Target, Ref: qualify(step.Ref, workflow),
			Error: step.Error, Examples: step.Examples, ExpectEmptyList: step.ExpectEmptyList,
			ExpectNoDispatch: step.ExpectNoDispatch, Fields: q.resolveFields(step.Fields, 0),
		})
	}
	return result
}

// Lookup returns the block named id. A workflow (<kind>.<id> or
// workflow.<id>) answers as a Slice shaped by include; every other block kind
// answers with its own fields, without its description unless include names
// it. An unknown id is an error that suggests IDs with the same last label.
func (q *Query) Lookup(id string, include map[string]bool) (any, error) {
	if workflow, ok := q.workflowByID(id); ok {
		return q.slice(workflow, include), nil
	}
	if entry, ok := q.elements[id]; ok {
		return struct {
			Slice string `json:"slice"`
			Element
		}{workflowID(entry.workflow), q.element(entry.workflow.ID, entry.element, include)}, nil
	}
	if _, ok := q.events[id]; ok {
		event, _ := q.Event(id)
		if !include[IncludeDescription] {
			event.Description = ""
		}
		return event, nil
	}
	if fieldType, ok := q.fieldTypes[id]; ok {
		resolved := q.resolveField(model.Field{Name: fieldType.ID, Type: id}, 0)
		return resolved, nil
	}
	if aggregate, ok := q.aggregates[id]; ok {
		return stripped(aggregate, include)
	}
	if context, ok := q.contexts[strings.TrimPrefix(id, "bounded_context.")]; ok && strings.HasPrefix(id, "bounded_context.") {
		return q.contextSummary(context, include[IncludeDescription]), nil
	}
	if strings.HasPrefix(id, "scenario.") {
		if scenario, ok := q.scenarioByID(id); ok {
			return scenario, nil
		}
	}
	if id == "board" {
		return struct {
			Board    []string `json:"board"`
			OffBoard []string `json:"off_board,omitempty"`
		}{q.model.Board, q.model.OffBoard}, nil
	}
	if value, ok := q.catalogItem(id); ok {
		return stripped(value, include)
	}
	return nil, q.unknown(id)
}

func (q *Query) scenarioByID(id string) (Scenario, bool) {
	parts := strings.Split(id, ".")
	if len(parts) != 3 {
		return Scenario{}, false
	}
	workflow, ok := q.workflows[parts[1]]
	if !ok {
		return Scenario{}, false
	}
	for _, scenario := range workflow.Scenarios {
		if scenario.ID == parts[2] {
			return q.scenario(workflow.ID, scenario, true), true
		}
	}
	return Scenario{}, false
}

// catalogItem finds a top-level block that has no dedicated answer shape.
func (q *Query) catalogItem(id string) (any, bool) {
	kind, name, found := strings.Cut(id, ".")
	if !found {
		return nil, false
	}
	m := q.model
	switch kind {
	case "actor":
		return find(m.Actors, func(item model.Actor) bool { return item.ID == name })
	case "team", "system":
		return find(m.Owners, func(item model.Owner) bool { return item.Kind == kind && item.ID == name })
	case "chapter":
		return find(m.Chapters, func(item model.Chapter) bool { return item.ID == name })
	case "hotspot":
		return find(m.Hotspots, func(item model.Hotspot) bool { return item.ID == name })
	case "lifecycle":
		return find(m.Lifecycles, func(item model.Lifecycle) bool { return item.ID == name })
	case "evidence_source":
		return find(m.EvidenceSources, func(item model.EvidenceSource) bool { return item.ID == name })
	case "evidence":
		return find(m.Evidence, func(item model.Evidence) bool { return item.ID == name })
	case "decision":
		return find(m.Decisions, func(item model.Decision) bool { return item.ID == name })
	}
	return nil, false
}

func find[T any](items []T, match func(T) bool) (any, bool) {
	index := slices.IndexFunc(items, match)
	if index < 0 {
		return nil, false
	}
	return items[index], true
}

// stripped encodes value as a JSON object without title_present and, unless
// include names it, without description.
func stripped(value any, include map[string]bool) (any, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &object); err != nil {
		return nil, err
	}
	delete(object, "title_present")
	if !include[IncludeDescription] {
		delete(object, "description")
	}
	return object, nil
}

// ContextSummary is a bounded context with the IDs of its members.
type ContextSummary struct {
	ID          string   `json:"id"`
	Title       string   `json:"title,omitempty"`
	Description string   `json:"description,omitempty"`
	External    bool     `json:"external,omitempty"`
	Owner       string   `json:"owner,omitempty"`
	Aggregates  []string `json:"aggregates,omitempty"`
	FieldTypes  []string `json:"field_types,omitempty"`
	Events      []string `json:"events,omitempty"`
}

func (q *Query) contextSummary(context *model.Context, description bool) ContextSummary {
	summary := ContextSummary{ID: "bounded_context." + context.ID, Title: context.Title, External: context.External, Owner: context.Owner}
	if description {
		summary.Description = context.Description
	}
	for _, aggregate := range context.Aggregates {
		summary.Aggregates = append(summary.Aggregates, "aggregate."+context.ID+"."+aggregate.ID)
	}
	for _, fieldType := range context.FieldTypes {
		summary.FieldTypes = append(summary.FieldTypes, "field_type."+context.ID+"."+fieldType.ID)
	}
	for _, event := range context.Events {
		summary.Events = append(summary.Events, "event."+context.ID+"."+event.ID)
	}
	return summary
}

// unknown builds the error for an id that names no block. It suggests up to
// five IDs whose last label equals the last label of id.
func (q *Query) unknown(id string) error {
	last := id[strings.LastIndex(id, ".")+1:]
	var suggestions []string
	for _, known := range q.allIDs() {
		if known[strings.LastIndex(known, ".")+1:] == last {
			suggestions = append(suggestions, known)
		}
		if len(suggestions) == 5 {
			break
		}
	}
	if len(suggestions) == 0 {
		return fmt.Errorf("unknown id %q", id)
	}
	return fmt.Errorf("unknown id %q; did you mean %s", id, strings.Join(suggestions, ", "))
}

func (q *Query) allIDs() []string {
	var ids []string
	for index := range q.model.Workflows {
		workflow := &q.model.Workflows[index]
		ids = append(ids, workflowID(workflow))
		for elementIndex := range workflow.Elements {
			ids = append(ids, elementID(workflow.ID, &workflow.Elements[elementIndex]))
		}
		for _, scenario := range workflow.Scenarios {
			ids = append(ids, "scenario."+workflow.ID+"."+scenario.ID)
		}
	}
	for _, context := range q.model.Contexts {
		ids = append(ids, "bounded_context."+context.ID)
		for _, event := range context.Events {
			ids = append(ids, "event."+context.ID+"."+event.ID)
		}
		for _, fieldType := range context.FieldTypes {
			ids = append(ids, "field_type."+context.ID+"."+fieldType.ID)
		}
		for _, aggregate := range context.Aggregates {
			ids = append(ids, "aggregate."+context.ID+"."+aggregate.ID)
		}
	}
	for _, chapter := range q.model.Chapters {
		ids = append(ids, "chapter."+chapter.ID)
	}
	return ids
}

// --- em_scenarios -----------------------------------------------------------

// ScenariosResult is the Given/When/Then list of one slice.
type ScenariosResult struct {
	Slice     string     `json:"slice"`
	Scenarios []Scenario `json:"scenarios"`
}

// Scenarios returns the scenarios of the slice named id, without their
// descriptions.
func (q *Query) Scenarios(id string) (ScenariosResult, error) {
	workflow, ok := q.workflowByID(id)
	if !ok {
		return ScenariosResult{}, q.unknown(id)
	}
	scenarios := q.scenarios(workflow, false)
	if scenarios == nil {
		scenarios = []Scenario{}
	}
	return ScenariosResult{Slice: workflowID(workflow), Scenarios: scenarios}, nil
}

// --- em_event ---------------------------------------------------------------

// EventResult is one catalog event, its resolved fields, the slices whose
// flow writes it, and the slices whose flow reads it.
type EventResult struct {
	ID             string   `json:"id"`
	Title          string   `json:"title,omitempty"`
	Description    string   `json:"description,omitempty"`
	BoundedContext string   `json:"bounded_context"`
	External       bool     `json:"external,omitempty"`
	Aggregate      string   `json:"aggregate,omitempty"`
	Fields         []Field  `json:"fields,omitempty"`
	EmittedBy      []string `json:"emitted_by"`
	ReadBy         []string `json:"read_by"`
}

// Event describes the catalog event named id (event.<context>.<id>).
func (q *Query) Event(id string) (EventResult, error) {
	entry, ok := q.events[id]
	if !ok {
		return EventResult{}, q.unknown(id)
	}
	result := EventResult{
		ID: id, Title: entry.event.Title, Description: entry.event.Semantic.Description,
		BoundedContext: entry.context.ID, External: entry.context.External,
		Aggregate: canonicalAggregate(entry.context.ID, entry.event.Semantic.Aggregate), Fields: q.resolveFields(entry.fields, 0),
		EmittedBy: []string{}, ReadBy: []string{},
	}
	for index := range q.model.Workflows {
		workflow := &q.model.Workflows[index]
		emits, reads := false, false
		for _, element := range workflow.Elements {
			emits = emits || slices.Contains(element.To, id)
			reads = reads || slices.Contains(element.From, id)
		}
		if emits {
			result.EmittedBy = append(result.EmittedBy, workflowID(workflow))
		}
		if reads {
			result.ReadBy = append(result.ReadBy, workflowID(workflow))
		}
	}
	return result, nil
}

// --- em_impact --------------------------------------------------------------

// FieldSourceRef names one field_source by its slice and its target.
type FieldSourceRef struct {
	Slice  string `json:"slice"`
	Target string `json:"target"`
}

// ImpactResult lists what a change to Target touches.
type ImpactResult struct {
	Target       string           `json:"target"`
	Carriers     []string         `json:"carriers,omitempty"`
	Slices       []string         `json:"slices"`
	Scenarios    []string         `json:"scenarios"`
	Screens      []string         `json:"screens"`
	FieldSources []FieldSourceRef `json:"field_sources"`
}

// ImpactOfEvent lists the slices whose flow, scenarios, or field sources
// name the event, the scenarios with a step on it, the screens of those
// slices, and the field sources that read or write one of its fields.
func (q *Query) ImpactOfEvent(id string) (ImpactResult, error) {
	if _, ok := q.events[id]; !ok {
		return ImpactResult{}, q.unknown(id)
	}
	return q.impact(id, map[string]bool{id: true}, func(string, []string) bool { return true }, nil), nil
}

// ImpactOfField accepts a field type (field_type.<context>.<id>) or one field
// of a block (<event or element id>.<field path>). For a field type, every
// event and element that has a field of that type carries it. For a block
// field, that block carries it, and field sources match on the path.
func (q *Query) ImpactOfField(reference string) (ImpactResult, error) {
	if _, ok := q.fieldTypes[reference]; ok {
		carriers := map[string]bool{}
		for id, fields := range q.carriers {
			if usesType(fields, reference) {
				carriers[id] = true
			}
		}
		matches := func(element string, path []string) bool {
			field, ok := fieldAt(q.carriers[element], path)
			return ok && (field.Type == reference || usesType(field.Fields, reference))
		}
		return q.impact(reference, carriers, matches, func(fields []model.Field) bool { return usesType(fields, reference) }), nil
	}
	if parts := strings.SplitN(reference, ".", 4); len(parts) == 4 {
		carrier := strings.Join(parts[:3], ".")
		fields, ok := q.carriers[carrier]
		if !ok {
			return ImpactResult{}, q.unknown(carrier)
		}
		path := parts[3]
		segments := strings.Split(path, ".")
		field, found := fieldAt(fields, segments)
		if !found {
			return ImpactResult{}, fmt.Errorf("%s has no field %q", carrier, path)
		}
		matches := func(element string, sourcePath []string) bool {
			return element == carrier && slices.Equal(sourcePath[:min(len(sourcePath), len(segments))], segments)
		}
		fieldType := q.fieldTypeOf(field)
		screenMatch := func(screenFields []model.Field) bool {
			if fieldType != "" {
				return usesType(screenFields, fieldType)
			}
			_, has := fieldAt(screenFields, segments)
			return has
		}
		return q.impact(reference, map[string]bool{carrier: true}, matches, screenMatch), nil
	}
	if strings.HasPrefix(reference, "field_type.") {
		return ImpactResult{}, q.unknown(reference)
	}
	return ImpactResult{}, fmt.Errorf("field %q must be field_type.<context>.<id> or <event or element id>.<field path>", reference)
}

// impact collects the blocks touched through the carriers. sourceMatch
// selects the field_source inputs and targets that name the field. screenMatch
// selects screens, and scenario steps, by their own fields; nil selects every
// screen of a touched slice and no step by its fields.
func (q *Query) impact(target string, carriers map[string]bool, sourceMatch func(string, []string) bool, screenMatch func([]model.Field) bool) ImpactResult {
	result := ImpactResult{Target: target, Slices: []string{}, Scenarios: []string{}, Screens: []string{}, FieldSources: []FieldSourceRef{}}
	for id := range carriers {
		if id != target {
			result.Carriers = append(result.Carriers, id)
		}
	}
	slices.Sort(result.Carriers)
	for index := range q.model.Workflows {
		workflow := &q.model.Workflows[index]
		touched := false
		for elementIndex := range workflow.Elements {
			element := &workflow.Elements[elementIndex]
			if carriers[elementID(workflow.ID, element)] {
				touched = true
			}
			for _, reference := range slices.Concat(element.From, element.To) {
				if carriers[reference] {
					touched = true
				}
			}
		}
		for _, scenario := range workflow.Scenarios {
			for _, step := range scenario.Steps {
				if carriers[qualify(step.Ref, workflow.ID)] || (screenMatch != nil && screenMatch(step.Fields)) {
					result.Scenarios = append(result.Scenarios, "scenario."+workflow.ID+"."+scenario.ID)
					touched = true
					break
				}
			}
		}
		for _, source := range workflow.FieldSources {
			hit := false
			for _, reference := range append([]model.FieldReference{source.Target}, source.Inputs...) {
				if carriers[reference.Element] && sourceMatch(reference.Element, reference.Path) {
					hit = true
				}
			}
			if hit {
				result.FieldSources = append(result.FieldSources, FieldSourceRef{Slice: workflowID(workflow), Target: fieldReference(source.Target)})
				touched = true
			}
		}
		if !touched {
			continue
		}
		result.Slices = append(result.Slices, workflowID(workflow))
		for elementIndex := range workflow.Elements {
			element := &workflow.Elements[elementIndex]
			if element.Kind != model.Screen {
				continue
			}
			if screenMatch == nil || screenMatch(element.Fields) || carriers[elementID(workflow.ID, element)] {
				result.Screens = append(result.Screens, elementID(workflow.ID, element))
			}
		}
	}
	return result
}

// --- em_chapter -------------------------------------------------------------

// ChapterResult is one chapter with its slices in board order.
type ChapterResult struct {
	ID          string       `json:"id"`
	Title       string       `json:"title,omitempty"`
	Description string       `json:"description,omitempty"`
	Slices      []IndexEntry `json:"slices"`
}

// Chapter returns the chapter named id (chapter.<id> or <id>). Its slices
// follow the story order of the board, then off-board workflows by ID.
func (q *Query) Chapter(id string) (ChapterResult, error) {
	name := strings.TrimPrefix(id, "chapter.")
	index := slices.IndexFunc(q.model.Chapters, func(chapter model.Chapter) bool { return chapter.ID == name })
	if index < 0 {
		return ChapterResult{}, q.unknown("chapter." + name)
	}
	chapter := q.model.Chapters[index]
	result := ChapterResult{ID: "chapter." + chapter.ID, Title: chapter.Title, Description: chapter.Description, Slices: []IndexEntry{}}
	for workflowIndex := range q.model.Workflows {
		workflow := &q.model.Workflows[workflowIndex]
		if q.chapterOf[workflow.ID] == chapter.ID {
			result.Slices = append(result.Slices, q.indexEntry(workflow))
		}
	}
	return result, nil
}

// --- em_search --------------------------------------------------------------

// SearchHit is one block whose title or description contains the text.
type SearchHit struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title,omitempty"`
}

// SearchResult holds at most 20 hits. Truncated is true when more blocks
// matched.
type SearchResult struct {
	Hits      []SearchHit `json:"hits"`
	Truncated bool        `json:"truncated,omitempty"`
}

// Search finds blocks whose title or description contains text, ignoring
// case. Slices come first in story order, then their elements and
// scenarios, then catalog blocks.
func (q *Query) Search(text string) (SearchResult, error) {
	needle := strings.ToLower(strings.TrimSpace(text))
	if needle == "" {
		return SearchResult{}, fmt.Errorf("text must not be empty")
	}
	result := SearchResult{Hits: []SearchHit{}}
	add := func(id, kind, title string, texts ...string) {
		for _, candidate := range append([]string{title}, texts...) {
			if strings.Contains(strings.ToLower(candidate), needle) {
				if len(result.Hits) == maxSearchResults {
					result.Truncated = true
					return
				}
				result.Hits = append(result.Hits, SearchHit{ID: id, Kind: kind, Title: title})
				return
			}
		}
	}
	for index := range q.model.Workflows {
		workflow := &q.model.Workflows[index]
		add(workflowID(workflow), string(workflow.Kind), workflow.Title, workflow.Description)
	}
	for index := range q.model.Workflows {
		workflow := &q.model.Workflows[index]
		for elementIndex := range workflow.Elements {
			element := &workflow.Elements[elementIndex]
			add(elementID(workflow.ID, element), string(element.Kind), element.Title, element.Semantic.Description, element.Semantic.Question)
		}
		for _, scenario := range workflow.Scenarios {
			add("scenario."+workflow.ID+"."+scenario.ID, "scenario", scenario.Title, scenario.Description)
		}
	}
	for _, context := range q.model.Contexts {
		add("bounded_context."+context.ID, "bounded_context", context.Title, context.Description)
		for _, event := range context.Events {
			add("event."+context.ID+"."+event.ID, "event", event.Title, event.Semantic.Description)
		}
		for _, aggregate := range context.Aggregates {
			add("aggregate."+context.ID+"."+aggregate.ID, "aggregate", aggregate.Title, aggregate.Description)
		}
	}
	for _, chapter := range q.model.Chapters {
		add("chapter."+chapter.ID, "chapter", chapter.Title, chapter.Description)
	}
	for _, actor := range q.model.Actors {
		add("actor."+actor.ID, "actor", actor.Title, actor.Description)
	}
	for _, hotspot := range q.model.Hotspots {
		add("hotspot."+hotspot.ID, "hotspot", hotspot.Question, hotspot.Description)
	}
	for _, decision := range q.model.Decisions {
		add("decision."+decision.ID, "decision", decision.Title, decision.Description, decision.Statement)
	}
	for _, lifecycle := range q.model.Lifecycles {
		add("lifecycle."+lifecycle.ID, "lifecycle", lifecycle.Title, lifecycle.Description)
	}
	return result, nil
}
