package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// §3.5, B17: archivada es solo lectura para todos (también su admin) y sigue en /auth/me;
// desactivada o con el borrado pedido da el mismo 404 que un área que no existe, y sale de
// /auth/me y del Compartido de otras áreas; el slug viejo de un área renombrada sigue sirviendo
// a sus miembros y a nadie más. Todo es solo del superadmin; borrar pide reautenticarse y
// escribir el slug.
func TestAreaLifecycle(t *testing.T) {
	f := newFixture(t)
	create(t, f, "editorTI", "red")
	id := f.wsID(t, "ti")
	base := "/api/admin/workspaces/" + id
	put := func(path, body string, want int) {
		t.Helper()
		if w := f.do("super", "PUT", base+path, body); w.Code != want {
			t.Fatalf("PUT %s %s: %d %s", path, body, w.Code, w.Body)
		}
	}
	for _, who := range []string{"adminTI", "editorTI"} {
		if c := f.do(who, "PUT", base+"/status", `{"status":"archived"}`).Code; c != http.StatusNotFound {
			t.Errorf("%s changes the status: %d", who, c)
		}
	}

	put("/status", `{"status":"archived"}`, http.StatusNoContent)
	for _, who := range []string{"editorTI", "adminTI"} {
		if w := f.do(who, "PUT", "/api/w/ti/pages/red", `{"title":"red","markdown":"y","base_revision":1}`); w.Code != http.StatusConflict ||
			!strings.Contains(w.Body.String(), "area_archived") {
			t.Errorf("%s writes in an archived area: %d %s", who, w.Code, w.Body)
		}
	}
	if c := f.do("viewerTI", "GET", "/api/w/ti/pages/red", "").Code; c != http.StatusOK {
		t.Errorf("reading an archived area: %d", c)
	}
	if b := f.do("editorTI", "GET", "/api/auth/me", "").Body.String(); !strings.Contains(b, `"archived":true`) {
		t.Errorf("me does not say archived: %s", b)
	}
	put("/status", `{"status":"active"}`, http.StatusNoContent)
	if w := f.do("editorTI", "PUT", "/api/w/ti/pages/red", `{"title":"red","markdown":"y","base_revision":1}`); w.Code != http.StatusNoContent {
		t.Errorf("writing after unarchiving: %d %s", w.Code, w.Body)
	}

	put("/status", `{"status":"deactivated"}`, http.StatusNoContent)
	for _, who := range []string{"adminTI", "viewerTI"} {
		if c := f.do(who, "GET", "/api/w/ti/tree", "").Code; c != http.StatusNotFound {
			t.Errorf("%s sees a deactivated area: %d", who, c)
		}
		if strings.Contains(f.do(who, "GET", "/api/auth/me", "").Body.String(), `"slug":"ti"`) {
			t.Errorf("%s has a deactivated area in me", who)
		}
	}
	put("/status", `{"status":"nope"}`, http.StatusUnprocessableEntity)
	put("/status", `{"status":"active"}`, http.StatusNoContent)

	put("/slug", `{"slug":"Mal Slug"}`, http.StatusUnprocessableEntity)
	put("/slug", `{"slug":"finanzas"}`, http.StatusConflict)
	put("/slug", `{"slug":"tecnologia"}`, http.StatusNoContent)
	for path, want := range map[string]int{"/api/w/ti/pages/red": 200, "/api/w/tecnologia/pages/red": 200} {
		if c := f.do("viewerTI", "GET", path, "").Code; c != want {
			t.Errorf("member %s: %d", path, c)
		}
		if c := f.do("adminFin", "GET", path, "").Code; c != http.StatusNotFound {
			t.Errorf("non-member %s: %d", path, c)
		}
	}
	if b := f.do("viewerTI", "GET", "/api/auth/me", "").Body.String(); !strings.Contains(b, `"aliases":["ti"]`) || !strings.Contains(b, `"slug":"tecnologia"`) {
		t.Errorf("me after renaming: %s", b)
	}
	if b := f.do("adminFin", "GET", "/api/auth/me", "").Body.String(); strings.Contains(b, `"ti"`) {
		t.Errorf("a non-member learns the old slug: %s", b)
	}

	if c := f.do("super", "POST", base+"/delete", `{"confirm":"tecnologia"}`).Code; c == http.StatusOK {
		t.Fatal("delete without reauthenticating")
	}
	f.reauth(t, "super")
	if w := f.do("super", "POST", base+"/delete", `{"confirm":"ti"}`); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("delete with the wrong slug: %d", w.Code)
	}
	if w := f.do("super", "POST", base+"/delete", `{"confirm":"tecnologia"}`); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "delete_at") {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if c := f.do("adminTI", "GET", "/api/w/tecnologia/tree", "").Code; c != http.StatusNotFound {
		t.Errorf("an area pending deletion is visible: %d", c)
	}
	put("/status", `{"status":"archived"}`, http.StatusConflict)
	if c := f.do("super", "DELETE", base+"/delete", "").Code; c != http.StatusNoContent {
		t.Fatalf("cancel: %d", c)
	}
	if c := f.do("adminTI", "GET", "/api/w/tecnologia/tree", "").Code; c != http.StatusOK {
		t.Errorf("after cancelling: %d", c)
	}
	events := auditOf(t, f, "super", "/api/admin/audit")
	for _, action := range []string{"ws.archive", "ws.unarchive", "ws.deactivate", "ws.reactivate", "ws.slug_change", "ws.delete_request", "ws.delete_cancel"} {
		if find(events, action, "super") == nil {
			t.Errorf("%s is not audited", action)
		}
	}
}

// Área para toda la empresa (§3.6): marcada, toda cuenta activa es lectora, también las nuevas;
// quien ya tenía un rol lo conserva. Solo el superadmin la marca.
func TestEveryoneArea(t *testing.T) {
	f := newFixture(t)
	f.expect(t, "adminFin", "PUT", "/api/w/finanzas/pages/aviso", `{"title":"aviso","markdown":"x","base_revision":0}`, http.StatusNoContent)
	base := "/api/admin/workspaces/" + f.wsID(t, "finanzas")
	for _, who := range []string{"adminFin", "adminTI", "outsider"} {
		if c := f.do(who, "PUT", base+"/everyone", `{"everyone":true}`).Code; c != http.StatusNotFound {
			t.Errorf("%s marks the area: %d", who, c)
		}
	}
	if c := f.do("outsider", "GET", "/api/w/finanzas/pages/aviso", "").Code; c != http.StatusNotFound {
		t.Fatalf("outsider before: %d", c)
	}
	f.expect(t, "super", "PUT", base+"/everyone", `{"everyone":true}`, http.StatusNoContent)
	for _, who := range []string{"outsider", "viewerTI", "editorTI"} {
		if c := f.do(who, "GET", "/api/w/finanzas/pages/aviso", "").Code; c != http.StatusOK {
			t.Errorf("%s reads the everyone area: %d", who, c)
		}
		if c := f.do(who, "PUT", "/api/w/finanzas/pages/aviso", `{"title":"x","markdown":"y","base_revision":1}`).Code; c != http.StatusNotFound {
			t.Errorf("%s writes in it as a viewer: %d", who, c)
		}
	}
	role := func(email string) (r string) {
		t.Helper()
		f.db.Read.QueryRow(`SELECT m.role FROM workspace_members m JOIN users u ON u.id = m.user_id JOIN workspaces w ON w.id = m.workspace_id
			WHERE w.slug = 'finanzas' AND u.email = ?`, email).Scan(&r)
		return r
	}
	if r := role("adminFin@empresa.cl"); r != "admin" {
		t.Errorf("the admin keeps the role: %q", r)
	}
	// Una cuenta nueva entra sola, por cualquier camino de alta.
	f.expect(t, "super", "POST", "/api/admin/users", `{"email":"nueva@empresa.cl","full_name":"Nueva"}`, http.StatusCreated)
	if r := role("nueva@empresa.cl"); r != "viewer" {
		t.Errorf("new account: %q, want viewer", r)
	}
	// Desmarcarla no saca a nadie: el admin decide.
	f.expect(t, "super", "PUT", base+"/everyone", `{"everyone":false}`, http.StatusNoContent)
	if r := role("outsider@empresa.cl"); r != "viewer" {
		t.Errorf("after unmarking: %q", r)
	}
	f.expect(t, "super", "POST", "/api/admin/users", `{"email":"otra@empresa.cl","full_name":"Otra"}`, http.StatusCreated)
	if r := role("otra@empresa.cl"); r != "" {
		t.Errorf("new account after unmarking: %q", r)
	}

	// Purgar ahora: sin plazo de gracia, se borra todo en el momento.
	f.reauth(t, "super")
	f.expect(t, "super", "POST", base+"/delete", `{"confirm":"finanzas","purge_now":true}`, http.StatusOK)
	for query, want := range map[string]int{
		`SELECT COUNT(*) FROM workspaces WHERE slug = 'finanzas'`:  0,
		`SELECT COUNT(*) FROM audit_log WHERE action = 'ws.purge'`: 1,
	} {
		if n := f.count(t, query); n != want {
			t.Errorf("%s: %d, want %d", query, n, want)
		}
	}
}
