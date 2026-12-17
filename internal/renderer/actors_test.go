package renderer

import (
	"reflect"
	"testing"

	"github.com/event-modeling-hcl/eventmodeling-hcl/internal/model"
)

func TestBuildViewModel_CarriesActorRoleDataWithIDs(t *testing.T) {
	view := BuildViewModel("roles.em.hcl", &model.Model{
		Actors: []model.Actor{{
			ID: "link_signer", Title: "Link signer", TitlePresent: true, AuthRequired: true, Tags: []string{"side:client"},
			DesignatedBy: "The client.", AlsoActsIn: []string{"workflow.open_link"}, Rights: []string{"Approves."},
			MayAlsoBe: []string{"actor.client_admin"}, MustNotAlsoBe: []string{"actor.custodian"},
			Risks: []model.Risk{{Description: "Signs blind.", On: "workflow.sign_request"}, {Description: "Loses the device."}},
		}},
		ActorGroups: []model.ActorGroup{{
			ID: "pair", Tags: []string{"side:client"}, Members: []model.GroupMember{{Actor: "actor.link_signer", Count: "2"}},
			Workflows: []string{"workflow.sign_request"}, Risks: []model.Risk{{Description: "Agree on a wrong link."}},
		}},
	})

	signer := view.Actors["link_signer"]
	want := Actor{
		Title: "Link signer", AuthRequired: true, Tags: []string{"side:client"}, DesignatedBy: "The client.",
		AlsoActsIn: []string{"open_link"}, Rights: []string{"Approves."},
		MayAlsoBe: []string{"client_admin"}, MustNotAlsoBe: []string{"custodian"},
		Risks: []Risk{{Text: "Signs blind.", Workflow: "sign_request"}, {Text: "Loses the device."}},
	}
	if !reflect.DeepEqual(signer, want) {
		t.Fatalf("actor = %#v, want %#v", signer, want)
	}
	wantGroups := []ActorGroup{{
		ID: "pair", Title: "pair", Tags: []string{"side:client"}, Members: []GroupMember{{Actor: "link_signer", Count: "2"}},
		Workflows: []string{"sign_request"}, Risks: []Risk{{Text: "Agree on a wrong link."}},
	}}
	if !reflect.DeepEqual(view.ActorGroups, wantGroups) {
		t.Fatalf("actor groups = %#v, want %#v", view.ActorGroups, wantGroups)
	}
}

func TestBuildViewModel_ActorGroupsIsEmptyNotNull(t *testing.T) {
	view := BuildViewModel("empty.em.hcl", &model.Model{})

	if view.ActorGroups == nil {
		t.Fatal("actor groups = nil, want an empty list so the viewer data has []")
	}
}
