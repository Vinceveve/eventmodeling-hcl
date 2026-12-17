package validator

import (
	"fmt"

	"github.com/hashicorp/hcl/v2"

	"github.com/event-modeling-hcl/eventmodeling-hcl/internal/syntax"
)

// validateActor checks an actor block: its literal attributes, the role data
// that it can state, and its risk blocks. The workflows of also_acts_in and of
// each risk must be declared, and so must the actors of may_also_be and
// must_not_also_be. An actor that names itself in these two lists, or that
// names one actor in both, is EM019.
func (v *modelValidator) validateActor(block *hcl.Block) hcl.Diagnostics {
	schema := syntax.ActorSchema()
	content, diagnostics := syntax.Content(block.Body, schema)
	diagnostics = append(diagnostics, validateLiteralAttributes(content.Attributes, schema.Attributes, actorRule)...)
	diagnostics = append(diagnostics, nonEmptyTexts(content.Attributes, "side", "designated_by", "holds", "summary", "rights", "cannot", "categories", "sources", "to_validate")...)
	if workflows := content.Attributes["also_acts_in"]; workflows != nil {
		diagnostics = append(diagnostics, v.validateReferenceList(workflows, "workflow", "")...)
	}
	id := block.Labels[0]
	listed := map[string]string{}
	for _, name := range []string{"may_also_be", "must_not_also_be"} {
		attribute := content.Attributes[name]
		if attribute == nil {
			continue
		}
		diagnostics = append(diagnostics, v.validateReferenceList(attribute, "actor", "")...)
		for _, entry := range v.declaredEntries(attribute, "actor", v.index.actors) {
			switch {
			case entry.id == id:
				diagnostics = append(diagnostics, errorDiagnostic(codeInvalidActorRoles, entry.subject, "Invalid actor roles", fmt.Sprintf("actor.%s names itself in %s.", id, name)))
			case listed[entry.id] == name:
				diagnostics = append(diagnostics, errorDiagnostic(codeInvalidActorRoles, entry.subject, "Invalid actor roles", fmt.Sprintf("actor.%s is listed more than once in %s.", entry.id, name)))
			case listed[entry.id] != "":
				diagnostics = append(diagnostics, errorDiagnostic(codeInvalidActorRoles, entry.subject, "Invalid actor roles", fmt.Sprintf("actor.%s is in both may_also_be and must_not_also_be of actor.%s.", entry.id, id)))
			default:
				listed[entry.id] = name
			}
		}
	}
	diagnostics = append(diagnostics, v.validateRisks(content.Blocks)...)
	return diagnostics
}

// validateActorGroup checks an actor_group block: its literal attributes, its
// workflows, its risk blocks, and its members. A group needs at least one
// member, and names each actor in one member block only (EM019).
func (v *modelValidator) validateActorGroup(block *hcl.Block) hcl.Diagnostics {
	schema := syntax.ActorGroupSchema()
	content, diagnostics := syntax.Content(block.Body, schema)
	diagnostics = append(diagnostics, validateLiteralAttributes(content.Attributes, schema.Attributes, actorGroupRule)...)
	diagnostics = append(diagnostics, nonEmptyTexts(content.Attributes, "side", "can", "cannot", "categories", "sources", "to_validate")...)
	if workflows := content.Attributes["workflows"]; workflows != nil {
		diagnostics = append(diagnostics, v.validateReferenceList(workflows, "workflow", "")...)
	}
	diagnostics = append(diagnostics, v.validateRisks(content.Blocks)...)
	members := map[string]bool{}
	for _, child := range content.Blocks {
		if child.Type != "member" {
			continue
		}
		memberSchema := syntax.MemberSchema()
		member, memberDiagnostics := syntax.Content(child.Body, memberSchema)
		diagnostics = append(diagnostics, memberDiagnostics...)
		diagnostics = append(diagnostics, validateLiteralAttributes(member.Attributes, memberSchema.Attributes, memberRule)...)
		actor := member.Attributes["actor"]
		if actor == nil {
			continue
		}
		referenceDiagnostics := v.validateReference(actor, "actor", "")
		diagnostics = append(diagnostics, referenceDiagnostics...)
		if referenceDiagnostics.HasErrors() {
			continue
		}
		parts, _ := referenceParts(actor)
		if members[parts[1]] {
			diagnostics = append(diagnostics, errorDiagnostic(codeInvalidActorRoles, actor.Expr.Range(), "Invalid actor group", fmt.Sprintf("actor.%s is already a member of actor_group.%s.", parts[1], block.Labels[0])))
			continue
		}
		members[parts[1]] = true
	}
	if len(members) == 0 && !diagnostics.HasErrors() {
		diagnostics = append(diagnostics, errorDiagnostic(codeInvalidActorRoles, block.DefRange, "Invalid actor group", fmt.Sprintf("actor_group.%s must have at least one member block.", block.Labels[0])))
	}
	return diagnostics
}

// validateRisks checks the risk blocks among blocks: a non-empty description,
// and an optional on that names a declared workflow.
func (v *modelValidator) validateRisks(blocks hcl.Blocks) hcl.Diagnostics {
	var diagnostics hcl.Diagnostics
	for _, child := range blocks {
		if child.Type != "risk" {
			continue
		}
		schema := syntax.RiskSchema()
		content, contentDiagnostics := syntax.Content(child.Body, schema)
		diagnostics = append(diagnostics, contentDiagnostics...)
		diagnostics = append(diagnostics, validateLiteralAttributes(content.Attributes, schema.Attributes, riskRule)...)
		diagnostics = append(diagnostics, nonEmptyTexts(content.Attributes, "description")...)
		if on := content.Attributes["on"]; on != nil {
			diagnostics = append(diagnostics, v.validateReference(on, "workflow", "")...)
		}
	}
	return diagnostics
}

// nonEmptyTexts reports each named text attribute, or list of texts, that is
// empty or holds only whitespace.
func nonEmptyTexts(attributes hcl.Attributes, names ...string) hcl.Diagnostics {
	var diagnostics hcl.Diagnostics
	for _, name := range names {
		diagnostics = append(diagnostics, nonEmptyText(attributes[name])...)
	}
	return diagnostics
}

// referenceParts returns the parts of the traversal of attribute.
func referenceParts(attribute *hcl.Attribute) ([]string, bool) {
	traversal, diagnostics := absoluteTraversal(attribute)
	if diagnostics.HasErrors() {
		return nil, false
	}
	return traversalParts(traversal)
}

// declaredEntries returns the entries of a reference list that name a
// declared symbol of kind, in list order. validateReferenceList reports the
// malformed and unresolved entries.
func (v *modelValidator) declaredEntries(attribute *hcl.Attribute, kind string, declared map[string]bool) []workflowEntry {
	expressions, diagnostics := hcl.ExprList(attribute.Expr)
	if diagnostics.HasErrors() {
		return nil
	}
	var entries []workflowEntry
	for _, expression := range expressions {
		traversal, traversalDiagnostics := hcl.AbsTraversalForExpr(expression)
		if traversalDiagnostics.HasErrors() {
			continue
		}
		parts, ok := traversalParts(traversal)
		if !ok || len(parts) != 2 || parts[0] != kind || !declared[parts[1]] {
			continue
		}
		entries = append(entries, workflowEntry{id: parts[1], subject: expression.Range()})
	}
	return entries
}
