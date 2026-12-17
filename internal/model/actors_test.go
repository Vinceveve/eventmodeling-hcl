package model

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBuild_DecodesActorRoleDataAndGroups(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "valid", "actor-roles.em.hcl")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	model, diagnostics := loadTestModel(t, path, source)
	if diagnostics.HasErrors() {
		t.Fatalf("diagnostics = %s", diagnostics.Error())
	}

	var signer Actor
	for _, actor := range model.Actors {
		if actor.ID == "link_signer" {
			signer = actor
		}
	}
	want := Actor{
		ID: "link_signer", Title: "Link signer", TitlePresent: true, AuthRequired: true,
		Description: "Signs the request of the site link.", Side: "client",
		DesignatedBy: "The client, in the contract.", Holds: "A hardware wallet.",
		Summary: "Signs the certificate request of the leaf.", AlsoActsIn: []string{"workflow.open_link"},
		Rights: []string{"Approves the request on the device."}, Cannot: []string{"Open the link alone."},
		MayAlsoBe: []string{"actor.client_admin"}, MustNotAlsoBe: []string{"actor.custodian"},
		Risks: []Risk{
			{Description: "Signs a fingerprint that it did not check.", On: "workflow.sign_request"},
			{Description: "Loses the device."},
		},
		Categories: []string{"The vendor enforces two signatures."}, Sources: []string{"ADR-0072"},
		ToValidate: []string{"Can a link signer also make the request?"},
	}
	if !reflect.DeepEqual(signer, want) {
		t.Fatalf("link_signer = %#v, want %#v", signer, want)
	}

	if got := len(model.ActorGroups); got != 2 {
		t.Fatalf("actor groups = %d, want 2", got)
	}
	custodians, pair := model.ActorGroups[0], model.ActorGroups[1]
	if custodians.ID != "custodians" || pair.ID != "two_link_signers" {
		t.Fatalf("actor group order = %s, %s; want ID order", custodians.ID, pair.ID)
	}
	if want := []GroupMember{{Actor: "actor.custodian", Count: "N of M"}}; !reflect.DeepEqual(custodians.Members, want) {
		t.Fatalf("custodians members = %#v, want %#v", custodians.Members, want)
	}
	if want := []GroupMember{{Actor: "actor.link_signer", Count: "2"}}; !reflect.DeepEqual(pair.Members, want) {
		t.Fatalf("pair members = %#v, want %#v", pair.Members, want)
	}
	if want := []string{"workflow.sign_request", "workflow.open_link"}; !reflect.DeepEqual(pair.Workflows, want) {
		t.Fatalf("pair workflows = %v, want %v (source order)", pair.Workflows, want)
	}
	if want := []Risk{{Description: "The two agree to open a wrong link."}}; !reflect.DeepEqual(pair.Risks, want) {
		t.Fatalf("pair risks = %#v, want %#v", pair.Risks, want)
	}
}

func TestBuild_MemberCountDefaultsToOne(t *testing.T) {
	source := withBoard(`actor "custodian" {
  auth_required = true
}

actor_group "custodians" {
  member {
    actor = actor.custodian
  }
}
`)
	model, diagnostics := loadTestModel(t, "model.em.hcl", source)
	if diagnostics.HasErrors() {
		t.Fatalf("diagnostics = %s", diagnostics.Error())
	}

	if got := model.ActorGroups[0].Members[0].Count; got != "1" {
		t.Fatalf("count = %q, want \"1\"", got)
	}
}
