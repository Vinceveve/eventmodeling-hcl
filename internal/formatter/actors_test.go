package formatter

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFormat_OrdersActorRoleData(t *testing.T) {
	source := []byte(`actor "link_signer" {
  to_validate = ["Check it."]
  must_not_also_be = [actor.custodian]
  rights = ["Signs."]
  risk {
    on = workflow.sign_request
    description = "Signs blind."
  }
  side = "client"
  auth_required = true
  title = "Link signer"
  summary = "Signs the request."
}

actor_group "pair" {
  workflows = [workflow.sign_request]
  member {
    count = 2
    actor = actor.link_signer
  }
  can = ["Open the link."]
  side = "client"
  title = "The pair"
}
`)
	const want = `actor "link_signer" {
  title            = "Link signer"
  auth_required    = true
  side             = "client"
  summary          = "Signs the request."
  rights           = ["Signs."]
  must_not_also_be = [actor.custodian]
  to_validate      = ["Check it."]

  risk {
    description = "Signs blind."
    on          = workflow.sign_request
  }
}

actor_group "pair" {
  title     = "The pair"
  side      = "client"
  workflows = [workflow.sign_request]
  can       = ["Open the link."]

  member {
    actor = actor.link_signer
    count = 2
  }
}
`

	formatted, diagnostics := Format("model.em.hcl", source)

	if diagnostics.HasErrors() {
		t.Fatalf("diagnostics = %s", diagnostics.Error())
	}
	if got := string(formatted); got != want {
		t.Fatalf("formatted =\n%s\nwant\n%s", got, want)
	}
	again, _ := Format("model.em.hcl", formatted)
	if string(again) != want {
		t.Fatalf("second format changed the text:\n%s", again)
	}
}

func TestFormat_KeepsActorRolesFixtureUnchanged(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "valid", "actor-roles.em.hcl")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	formatted, diagnostics := Format(path, source)

	if diagnostics.HasErrors() {
		t.Fatalf("diagnostics = %s", diagnostics.Error())
	}
	if string(formatted) != string(source) {
		t.Fatalf("formatted fixture differs:\n%s", formatted)
	}
}
