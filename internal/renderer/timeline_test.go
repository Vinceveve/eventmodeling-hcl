package renderer

import (
	"strings"
	"testing"

	"github.com/event-modeling-hcl/eventmodeling-hcl/internal/version"
)

func TestRenderHTML_HasTimelinePage(t *testing.T) {
	view := &ViewModel{
		Title:    "Timeline",
		Version:  version.Spec,
		Actors:   map[string]Actor{},
		Contexts: map[string]Context{},
		Chapters: []Chapter{{ID: "c1", Title: "One", Description: "**UX:** The client signs.", Slices: []string{"example"}}},
		Slices:   []Slice{{ID: "example", Type: "state_change", Title: "Example"}},
	}
	html, err := RenderHTML(view)
	if err != nil {
		t.Fatalf("render HTML: %v", err)
	}
	for _, tc := range []struct {
		name     string
		expected string
	}{
		{name: "navigation link", expected: `id="t-timeline"`},
		{name: "actors link", expected: `id="t-actors"`},
		{name: "actors page", expected: `id="board-actors"`},
		{name: "actors route", expected: "#actor\\/"},
		{name: "actors entry point", expected: "window.renderActors"},
		{name: "shared slice facts", expected: "E.timelineData"},
		{name: "page container", expected: `id="board-timeline"`},
		{name: "route", expected: `hash === "#timeline"`},
		{name: "page entry point", expected: "window.renderTimeline"},
		{name: "host configuration", expected: "window.EMC_TIMELINE"},
		{name: "chapter description in the model", expected: `"description":"**UX:** The client signs."`},
		{name: "open a slice on the board", expected: "function focusSliceOnBoard"},
		{name: "the timeline hands the slice to the board", expected: `"emc-focus"`},
		{name: "the way back is labelled", expected: "← Timeline"},
		{name: "state kept across the reload of a chapter", expected: `"emc-timeline:"`},
		{name: "keep only the chapters of an actor", expected: `id="tl-mine"`},
		{name: "focus on slices without scenario", expected: `["scenarios", "No scenario"]`},
		{name: "scenario fact per slice", expected: "noScenario:"},
		{name: "two zoom stops", expected: `["out", "−"], [2, "Slices"], [3, "Detail"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(html, tc.expected) {
				t.Errorf("HTML missing %q", tc.expected)
			}
		})
	}
	for _, marker := range []string{stylesTimelineMarker, scriptTimelineMarker} {
		if strings.Contains(html, marker) {
			t.Errorf("HTML still contains %q", marker)
		}
	}
}
