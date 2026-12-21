package identity

// Permission is one capability a role grants (ADR 0012). Per-type scopes come later.
type Permission string

const (
	PermContentRead       Permission = "content.read"
	PermContentReadDrafts Permission = "content.read_drafts"
	PermContentWrite      Permission = "content.write"
	PermContentPublish    Permission = "content.publish"
	PermUsersManage       Permission = "users.manage"
)

// builtinRoles lists what each built-in role may do. Custom roles are a later increment.
var builtinRoles = map[string]map[Permission]bool{
	"admin": {
		PermContentRead: true, PermContentReadDrafts: true, PermContentWrite: true,
		PermContentPublish: true, PermUsersManage: true,
	},
	"editor": {
		PermContentRead: true, PermContentReadDrafts: true, PermContentWrite: true, PermContentPublish: true,
	},
	"viewer": {PermContentRead: true},
}

// Can reports whether an active user holds the permission through their role.
func Can(u User, p Permission) bool {
	if u.Status != StatusActive {
		return false
	}
	return builtinRoles[u.Role][p]
}

func knownRole(role string) bool {
	_, ok := builtinRoles[role]
	return ok
}
