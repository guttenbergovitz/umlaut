package httpapi

import "net/http"

// route is one HTTP route: its ServeMux pattern ("METHOD /path") and its handler.
type route struct {
	Pattern string
	Handler http.HandlerFunc
}

// bySlugRoute has a pattern that ServeMux will not hold beside the ID routes: /articles/by-slug/preview
// fits both it and {type}/{id}/preview. The router tries it first (ADR 0038); no record or user has the
// ID "by-slug", so it hides nothing.
const bySlugRoute = "GET /api/v1/{type}/by-slug/{slug}"

// routes lists every route the API serves. The router registers them from this list, and the
// contract tests check each one against contracts/openapi.yaml (ADR 0002, ADR 0021), so a route
// cannot be added without a contract entry.
func (h *handler) routes() []route {
	return []route{
		{"GET /api/v1/{type}", h.list},
		{"POST /api/v1/{type}", h.create},
		{"GET /api/v1/{type}/singleton", h.singleton},
		{"GET /api/v1/{type}/options", h.options},
		{"GET /api/v1/{type}/schema", h.jsonSchema},
		{bySlugRoute, h.bySlug},
		{"GET /api/v1/{type}/{id}", h.get},
		{"DELETE /api/v1/{type}/{id}", h.deleteRecord},
		{"GET /api/v1/{type}/trash", h.listTrash},
		{"POST /api/v1/{type}/{id}/restore", h.restoreFromTrash},
		{"POST /api/v1/{type}/{id}/purge", h.purge},
		{"PUT /api/v1/{type}/{id}", h.update},
		{"PATCH /api/v1/{type}/{id}", h.patchRecord},
		{"POST /api/v1/auth/token", h.issueToken},
		{"POST /api/v1/{type}/{id}/publish", h.publish},
		{"POST /api/v1/{type}/{id}/unpublish", h.unpublish},
		{"PUT /api/v1/{type}/{id}/schedule", h.putSchedule},
		{"DELETE /api/v1/{type}/{id}/schedule", h.deleteSchedule},
		{"POST /api/v1/{type}/{id}/discard", h.discard},
		{"POST /api/v1/{type}/{id}/preview-token", h.previewToken},
		{"GET /api/v1/{type}/{id}/preview", h.preview},
		{"GET /api/v1/{type}/{id}/translations/{locale}", h.getTranslation},
		{"PUT /api/v1/{type}/{id}/translations/{locale}", h.putTranslation},
		{"GET /api/v1/{type}/{id}/revisions", h.revisions},
		{"POST /api/v1/{type}/{id}/revisions/{seq}/restore", h.restore},
		{"POST /api/v1/admin/session", h.startSession},
		{"GET /api/v1/admin/session", h.currentSession},
		{"DELETE /api/v1/admin/session", h.endSession},
		{"GET /api/v1/audit", h.listAudit},
		{"GET /api/v1/users/{id}/tokens", h.listUserTokens},
		{"DELETE /api/v1/tokens/{id}", h.revokeToken},
		{"POST /api/v1/users", h.createUser},
		{"GET /api/v1/users", h.listUsers},
		{"PUT /api/v1/users/{id}/role", h.setUserRole},
		{"PUT /api/v1/users/{id}/status", h.setUserStatus},
		{"POST /api/v1/roles", h.createRole},
		{"GET /api/v1/roles", h.listRoles},
		{"DELETE /api/v1/roles/{role}", h.deleteRole},
		{"GET /api/v1/roles/{role}/types/{type}", h.roleType},
		{"PUT /api/v1/roles/{role}/types/{type}/grants/{action}", h.setGrant},
		{"PUT /api/v1/roles/{role}/types/{type}/fields/{field}", h.setFieldRule},
	}
}
