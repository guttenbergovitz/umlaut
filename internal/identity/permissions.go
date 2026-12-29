package identity

import (
	"context"
	"errors"
)

// Action is something a user does to a content type (ADR 0012).
type Action string

const (
	ActionCreate  Action = "create"
	ActionRead    Action = "read"
	ActionUpdate  Action = "update"
	ActionDelete  Action = "delete"
	ActionPublish Action = "publish"
	// ActionApprove decides about drafts of a type that asks for approval (ADR 0067). Only the
	// administrator has it unless granted.
	ActionApprove Action = "approve"
)

func (a Action) valid() bool {
	switch a {
	case ActionCreate, ActionRead, ActionUpdate, ActionDelete, ActionPublish, ActionApprove:
		return true
	}
	return false
}

// Scope says which records of a type an action may touch.
type Scope string

const (
	ScopeNone Scope = "none"
	ScopeOwn  Scope = "own"
	ScopeAll  Scope = "all"
)

func (s Scope) valid() bool {
	return s == ScopeNone || s == ScopeOwn || s == ScopeAll
}

// FieldRule says what a role may do with one field of a content type (ADR 0012).
type FieldRule string

const (
	FieldEditable FieldRule = "editable"
	FieldReadOnly FieldRule = "readonly"
	FieldHidden   FieldRule = "hidden"
)

func (f FieldRule) valid() bool {
	return f == FieldEditable || f == FieldReadOnly || f == FieldHidden
}

// Permission is a global capability, not tied to a content type.
type Permission string

// PermUsersManage lets an administrator manage accounts, roles and grants.
const PermUsersManage Permission = "users.manage"

// builtinDefaults are the grants of the built-in roles when no row overrides them
// (ADR 0012). The administrator is handled separately.
var builtinDefaults = map[string]map[Action]Scope{
	"editor": {ActionCreate: ScopeAll, ActionRead: ScopeAll, ActionUpdate: ScopeAll, ActionPublish: ScopeAll},
	"viewer": {ActionRead: ScopeAll},
}

// DefaultScope is what a role may do with a content type when no grant says otherwise. Forms have no
// defaults: see GrantedScope.
func DefaultScope(role string, act Action) Scope {
	if role == "admin" {
		return ScopeAll
	}
	if sc, ok := builtinDefaults[role][act]; ok {
		return sc
	}
	return ScopeNone
}

// BuiltinRoles lists the roles the service always provides. They are not stored, and they cannot be
// deleted.
func BuiltinRoles() []Role {
	return []Role{
		{Slug: "admin", Name: "Administrator", Description: "Full access, including users and roles."},
		{Slug: "editor", Name: "Editor", Description: "Creates, edits and publishes content."},
		{Slug: "viewer", Name: "Viewer", Description: "Reads content."},
	}
}

func isBuiltin(role string) bool {
	return role == "admin" || role == "editor" || role == "viewer"
}

// Can reports whether an active user holds a global permission. Only the administrator
// does, and custom roles never do.
func Can(u User, p Permission) bool {
	return u.Status == StatusActive && u.Role == "admin" && p == PermUsersManage
}

// GrantedScope is Scope without the defaults of the built-in roles: only a grant an administrator
// made counts, and administrators have everything. It guards data that reading content must not
// reach, such as form submissions.
func (s *Service) GrantedScope(ctx context.Context, u User, typ string, act Action) (Scope, error) {
	if u.ID == "" {
		return ScopeNone, nil
	}
	fresh, err := s.repo.GetUser(ctx, u.ID)
	if errors.Is(err, ErrNotFound) {
		return ScopeNone, nil
	}
	if err != nil || fresh.Status != StatusActive {
		return ScopeNone, err
	}
	if fresh.Role == "admin" {
		return ScopeAll, nil
	}
	grants, err := s.repo.Grants(ctx, fresh.Role, typ)
	if err != nil {
		return ScopeNone, err
	}
	if sc, ok := grants[act]; ok {
		return sc, nil
	}
	return ScopeNone, nil
}
