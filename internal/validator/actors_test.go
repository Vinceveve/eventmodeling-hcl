package validator

import (
	"os"
	"path/filepath"
	"testing"
)

// roleCatalog declares the workflow and the actors that the role tests name.
const roleCatalog = `
actor "client_admin" {
  auth_required = true
}

actor "custodian" {
  auth_required = true
}

bounded_context "site" {
  event "request_signed" {}
}

state_change "sign_request" {
  command "sign" {
    external_trigger = true
    to               = [event.site.request_signed]
  }
}
`

func TestValidateSource_AcceptsActorRoleData(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "testdata", "valid", "actor-roles.em.hcl"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	requireNoErrors(t, ValidateSource("actor-roles.em.hcl", source))
}

func TestValidateSource_AcceptsActorWithoutRoleData(t *testing.T) {
	requireNoErrors(t, validateModel(t, roleCatalog))
}

func TestValidateSource_RejectsInvalidActorRoleData(t *testing.T) {
	tests := []struct {
		name  string
		block string
		code  string
		want  string
	}{
		{"unknown workflow in also_acts_in", "also_acts_in = [workflow.missing]", "EM102", "workflow.missing is not declared"},
		{"actor in also_acts_in", "also_acts_in = [actor.custodian]", "EM101", "reference must target workflow.<id>"},
		{"unknown actor in may_also_be", "may_also_be = [actor.missing]", "EM102", "actor.missing is not declared"},
		{"self in must_not_also_be", "must_not_also_be = [actor.link_signer]", "EM019", "names itself in must_not_also_be"},
		{"actor in both lists", "may_also_be = [actor.custodian]\n  must_not_also_be = [actor.custodian]", "EM019", "in both may_also_be and must_not_also_be"},
		{"actor twice in one list", "may_also_be = [actor.custodian, actor.custodian]", "EM019", "listed more than once in may_also_be"},
		{"rights not a list", `rights = "Signs."`, "EM007", "rights must be a list of strings"},
		{"empty right", `rights = [" "]`, "EM007", "every entry of rights must be a non-empty string"},
		{"empty designated_by", `designated_by = ""`, "EM007", "designated_by must be a non-empty string"},
		{"empty tag", `tags = [""]`, "EM007", "every entry of tags must be a non-empty string"},
		{"removed attribute summary", `summary = "Signs."`, "", "Unsupported argument"},
		{"risk on unknown workflow", "risk {\n    description = \"Signs blind.\"\n    on = workflow.missing\n  }", "EM102", "workflow.missing is not declared"},
		{"risk without description", "risk {\n    on = workflow.sign_request\n  }", "", "Missing required argument"},
		{"unknown attribute", `role = "signer"`, "", "Unsupported argument"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			model := roleCatalog + "\nactor \"link_signer\" {\n  auth_required = true\n  " + test.block + "\n}\n"
			diagnostics := validateModel(t, model)
			requireDiagnostic(t, diagnostics, test.want)
			if test.code != "" && len(diagnosticsWithCode(diagnostics, test.code)) == 0 {
				t.Fatalf("diagnostics = %#v, want code %s", diagnostics, test.code)
			}
		})
	}
}

func TestValidateSource_RejectsInvalidActorGroup(t *testing.T) {
	tests := []struct {
		name  string
		block string
		code  string
		want  string
	}{
		{"no member", `title = "Nobody"`, "EM019", "must have at least one member block"},
		{"unknown member", "member {\n    actor = actor.missing\n  }", "EM102", "actor.missing is not declared"},
		{"member twice", "member {\n    actor = actor.custodian\n  }\n  member {\n    actor = actor.custodian\n  }", "EM019", "already a member"},
		{"zero count", "member {\n    actor = actor.custodian\n    count = 0\n  }", "EM007", "count must be a whole number of at least 1"},
		{"fractional count", "member {\n    actor = actor.custodian\n    count = 1.5\n  }", "EM007", "count must be a whole number of at least 1"},
		{"empty count", "member {\n    actor = actor.custodian\n    count = \"\"\n  }", "EM007", "count must be a whole number of at least 1"},
		{"unknown workflow", "workflows = [workflow.missing]\n  member {\n    actor = actor.custodian\n  }", "EM102", "workflow.missing is not declared"},
		{"empty right", "rights = [\"\"]\n  member {\n    actor = actor.custodian\n  }", "EM007", "every entry of rights must be a non-empty string"},
		{"removed attribute can", "can = [\"Opens.\"]\n  member {\n    actor = actor.custodian\n  }", "", "Unsupported argument"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			model := roleCatalog + "\nactor_group \"custodians\" {\n  " + test.block + "\n}\n"
			diagnostics := validateModel(t, model)
			requireDiagnostic(t, diagnostics, test.want)
			if test.code != "" && len(diagnosticsWithCode(diagnostics, test.code)) == 0 {
				t.Fatalf("diagnostics = %#v, want code %s", diagnostics, test.code)
			}
		})
	}
}

func TestValidateSource_AcceptsActorGroupCounts(t *testing.T) {
	for _, count := range []string{"", "count = 3", `count = "N of M"`, `count = "quorum"`} {
		t.Run(count, func(t *testing.T) {
			model := roleCatalog + "\nactor_group \"custodians\" {\n  member {\n    actor = actor.custodian\n    " + count + "\n  }\n}\n"
			requireNoErrors(t, validateModel(t, model))
		})
	}
}

func TestValidateSource_RejectsDuplicateActorGroup(t *testing.T) {
	group := "\nactor_group \"custodians\" {\n  member {\n    actor = actor.custodian\n  }\n}\n"

	diagnostics := validateModel(t, roleCatalog+group+group)

	if len(diagnosticsWithCode(diagnostics, "EM002")) != 1 {
		t.Fatalf("diagnostics = %#v, want one EM002", diagnostics)
	}
}

func TestValidateSource_AttachesHotspotsToActorsAndGroups(t *testing.T) {
	group := "\nactor_group \"custodians\" {\n  member {\n    actor = actor.custodian\n  }\n}\n"
	tests := []struct {
		name, on, code string
	}{
		{"actor", "actor.custodian", ""},
		{"actor group", "actor_group.custodians", ""},
		{"unknown actor group", "actor_group.missing", "EM102"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			model := roleCatalog + group + "\nhotspot \"who\" {\n  question = \"Who?\"\n  on       = " + test.on + "\n}\n"
			diagnostics := validateModel(t, model)
			if test.code == "" {
				requireNoErrors(t, diagnostics)
				return
			}
			if len(diagnosticsWithCode(diagnostics, test.code)) == 0 {
				t.Fatalf("diagnostics = %#v, want %s", diagnostics, test.code)
			}
		})
	}
}
