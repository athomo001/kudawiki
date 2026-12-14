package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/athomo001/kudawiki/internal/repo"
	"github.com/athomo001/kudawiki/internal/workspace"
	"github.com/go-chi/chi/v5"
)

type scopeKey struct{}

func withScope(r *http.Request, s repo.Scope) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), scopeKey{}, s))
}

func scopeOf(r *http.Request) repo.Scope { return r.Context().Value(scopeKey{}).(repo.Scope) }

// personalKey marca un pedido dentro de un espacio personal (§7); auditing, que es el superadmin
// mirando uno ajeno.
type personalKey struct{}

type personalSpace struct{ auditing bool }

func personalOf(r *http.Request) (personalSpace, bool) {
	p, ok := r.Context().Value(personalKey{}).(personalSpace)
	return p, ok
}

// areaRoutes es /api/w/{ws} (SPEC §14.3), detrás de WorkspaceBoundary.
func (a api) areaRoutes(r chi.Router) {
	r.Use(a.workspaceBoundary)
	a.pageRoutes(r)
	a.proposalRoutes(r)
	a.shareRoutes(r)
	a.sealedAreaRoutes(r)
	a.areaHomeRoutes(r)
	a.draftRoutes(r)
	a.templateRoutes(r)
	a.personalRoutes(r)
	a.readingRoutes(r)
	a.quizRoutes(r)
	r.With(a.requireRank(repo.RoleRank("admin"))).Get("/health", a.areaHealth)
	// Lo que en un espacio personal no tiene sentido, con un solo miembro (§7): configurar el área,
	// sus miembros y quién ve qué.
	r.Group(func(r chi.Router) {
		r.Use(a.areaOnly, a.requireRank(repo.RoleRank("admin")))
		r.Get("/settings", a.areaSettings)
		r.Patch("/settings", a.updateAreaSettings)
		r.Route("/members", a.memberRoutes)
		r.Get("/access-review", a.areaAccessReview)
		r.Post("/access-review", a.confirmAreaAccessReview)
		// Exportar e importar el área como Markdown (§13.8).
		r.Get("/export", a.exportArea)
		r.Post("/import", a.importArea)
	})
}

// workspaceBoundary inyecta el Scope. Área inexistente y área sin membresía dan el mismo
// 404, con una sola consulta en los dos casos (SPEC §3.3).
func (a api) workspaceBoundary(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m, err := a.Read.MembershipBySlug(r.Context(), chi.URLParam(r, "ws"), currentUser(r).ID)
		if errors.Is(err, repo.ErrNotFound) {
			a.auditPersonal(w, r, next)
			return
		}
		if err != nil {
			a.fail(w, r, err)
			return
		}
		if m.Kind == "personal" {
			r = r.WithContext(context.WithValue(r.Context(), personalKey{}, personalSpace{}))
		}
		// Archivada: solo lectura para todos, también su admin (§3.5). Va aquí, en la frontera,
		// para que ninguna ruta de escritura nueva se olvide de mirarlo; la vista previa del
		// editor es POST pero no escribe, y sin editor abierto no se pide.
		if m.Status == "archived" && r.Method != http.MethodGet && r.Method != http.MethodHead {
			a.error(w, r, http.StatusConflict, "area_archived", nil)
			return
		}
		next.ServeHTTP(w, withScope(r, repo.Scope{WsID: m.ID, MaxRank: repo.RoleRank(m.Role)}))
	})
}

// auditPersonal es el modo auditoría (§7): el superadmin puede leer el espacio personal de otra
// persona, nunca escribir en él, y cada pedido queda en la auditoría. Para cualquier otro, y para
// cualquier escritura, el 404 uniforme. Entrar pide reautenticarse (§8.2), y la confirmación vence
// a los 10 minutos como cualquier otra: leer más allá vuelve a pedirla.
func (a api) auditPersonal(w http.ResponseWriter, r *http.Request, next http.Handler) {
	slug := chi.URLParam(r, "ws")
	if r.Method != http.MethodGet || !strings.HasPrefix(slug, "~") {
		a.notFound(w, r)
		return
	}
	// Solo al superadmin se le pide: a los demás les toca el 404 de Audit, igual que siempre.
	if currentUser(r).IsGlobalAdmin && !a.reauthenticated(w, r) {
		return
	}
	ws, err := a.Personal.Audit(r.Context(), currentUser(r), slug, strings.TrimPrefix(r.URL.Path, "/api/w/"+slug))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	r = r.WithContext(context.WithValue(r.Context(), personalKey{}, personalSpace{auditing: true}))
	next.ServeHTTP(w, withScope(r, repo.Scope{WsID: ws.ID, MaxRank: repo.RoleRank("admin")}))
}

// areaOnly deja fuera del espacio personal las rutas que solo tienen sentido en un área.
func (a api) areaOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := personalOf(r); ok {
			a.notFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireRank es RoleGuard: sin el rol, el mismo 404 que si la ruta no existiera (SPEC §3.2).
func (a api) requireRank(min int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if scopeOf(r).MaxRank < min {
				a.notFound(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// memberRoutes las comparten el admin de área y el panel del superadmin; las diferencias
// de permisos (quién da el rol admin) las decide workspace.Service, no la ruta. Agregar a alguien,
// cambiarle el rol o quitárselo no pide reautenticarse (decisión del dueño del 2026-12-14, §8.2):
// queda en la auditoría y avisa a la persona.
func (a api) memberRoutes(r chi.Router) {
	r.Get("/", a.listMembers)
	r.Get("/candidates", a.memberCandidates)
	r.Post("/", a.setMember)
	r.Delete("/{user_id}", a.removeMember)
}

// memberCandidates sugiere cuentas para "Agregar persona" desde la segunda letra (§3.1): pocas,
// para que el diálogo no sirva para bajar la lista entera de la wiki.
func (a api) memberCandidates(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	out := []map[string]string{}
	if n := utf8.RuneCountInString(q); n < 2 || n > 100 {
		a.json(w, http.StatusOK, out)
		return
	}
	ms, err := a.Read.MemberCandidates(r.Context(), scopeOf(r), q, 8)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	for _, m := range ms {
		out = append(out, map[string]string{"email": m.Email, "full_name": m.FullName})
	}
	a.json(w, http.StatusOK, out)
}

func actor(r *http.Request) workspace.Actor {
	u := currentUser(r)
	return workspace.Actor{UserID: u.ID, Superadmin: u.IsGlobalAdmin}
}

func (a api) listMembers(w http.ResponseWriter, r *http.Request) {
	ms, err := a.Read.Members(r.Context(), scopeOf(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	// manual_role y ldap_role dicen de dónde viene el rol (§8.3.2): lo que solo da un grupo del
	// directorio no se cambia aquí, y ldap_group dice cuál.
	out := make([]map[string]string, len(ms))
	for i, m := range ms {
		out[i] = map[string]string{"user_id": m.UserID, "email": m.Email, "full_name": m.FullName, "role": m.Role,
			"manual_role": m.ManualRole, "ldap_role": m.LDAPRole, "ldap_group": m.Group}
	}
	a.json(w, http.StatusOK, out)
}

func (a api) setMember(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if !a.decode(w, r, &in) {
		return
	}
	if err := a.Workspaces.SetMember(r.Context(), actor(r), scopeOf(r), in.Email, in.Role); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a api) removeMember(w http.ResponseWriter, r *http.Request) {
	if err := a.Workspaces.RemoveMember(r.Context(), actor(r), scopeOf(r), chi.URLParam(r, "user_id")); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// areaSettings es la configuración del área para su admin (SPEC §14.3): nombre, descripción,
// propuestas (§5.1) e historial (§4.3); las excepciones por subárbol van en /approval-overrides.
func (a api) areaSettings(w http.ResponseWriter, r *http.Request) {
	ws, err := a.Read.WorkspaceByID(r.Context(), scopeOf(r).WsID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.json(w, http.StatusOK, map[string]any{"name": ws.Name, "description": ws.Description,
		"approval_mode": ws.ApprovalMode, "viewers_can_propose": ws.ViewersCanPropose,
		"require_change_summary": ws.RequireChangeSummary, "keep_last": ws.KeepLast, "keep_days": ws.KeepDays,
		"review_days": ws.ReviewDays, "quizzes_enabled": ws.QuizzesEnabled, "watermark_n2": ws.WatermarkN2})
}

func (a api) updateAreaSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name              *string `json:"name"`
		Description       *string `json:"description"`
		ApprovalMode      *string `json:"approval_mode"`
		ViewersCanPropose *bool   `json:"viewers_can_propose"`
		RequireSummary    *bool   `json:"require_change_summary"`
		KeepLast          *int    `json:"keep_last"`
		KeepDays          *int    `json:"keep_days"`
		ReviewDays        *int    `json:"review_days"`
		QuizzesEnabled    *bool   `json:"quizzes_enabled"`
		WatermarkN2       *bool   `json:"watermark_n2"`
	}
	if !a.decode(w, r, &in) {
		return
	}
	s := workspace.Settings{Name: in.Name, Description: in.Description, ApprovalMode: in.ApprovalMode, ViewersCanPropose: in.ViewersCanPropose,
		RequireChangeSummary: in.RequireSummary, KeepLast: in.KeepLast, KeepDays: in.KeepDays, ReviewDays: in.ReviewDays,
		QuizzesEnabled: in.QuizzesEnabled, WatermarkN2: in.WatermarkN2}
	if err := a.Workspaces.Update(r.Context(), scopeOf(r), s); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// areaHealth es la salud del área para su admin (SPEC §13.7).
func (a api) areaHealth(w http.ResponseWriter, r *http.Request) {
	ws, err := a.Read.WorkspaceByID(r.Context(), scopeOf(r).WsID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.health(w, r, []repo.Workspace{ws}, false)
}
