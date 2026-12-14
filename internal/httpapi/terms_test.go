package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// §8.8, revisión KC-04: con condiciones de uso, quien no aceptó la versión vigente solo puede
// verlas, aceptarlas o salir. Aceptar queda en la auditoría, y un texto nuevo las vuelve a pedir.
func TestTerms(t *testing.T) {
	f := newFixture(t)
	// Sin condiciones no se pide nada.
	f.expect(t, "editorTI", "GET", "/api/w/ti/tree", "", http.StatusOK)

	f.expect(t, "super", "PATCH", "/api/admin/site", `{"terms":"Uso exclusivo del personal.\nNo compartir fuera de la empresa."}`, http.StatusOK)
	pending := func(who string) (text, rev string) {
		var me struct {
			Terms *struct{ Text, Rev string } `json:"terms"`
		}
		_ = json.Unmarshal([]byte(f.expect(t, who, "GET", "/api/auth/me", "", http.StatusOK)), &me)
		if me.Terms == nil {
			return "", ""
		}
		return me.Terms.Text, me.Terms.Rev
	}
	text, rev := pending("editorTI")
	if !strings.Contains(text, "No compartir") || rev == "" {
		t.Fatalf("terms = %q %q", text, rev)
	}
	if w := f.do("editorTI", "GET", "/api/w/ti/tree", ""); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "terms_required") {
		t.Errorf("before accepting: %d %s", w.Code, w.Body)
	}
	f.expect(t, "editorTI", "POST", "/api/me/terms", `{"rev":"otra"}`, http.StatusConflict)
	f.expect(t, "editorTI", "POST", "/api/me/terms", `{"rev":"`+rev+`"}`, http.StatusNoContent)
	f.expect(t, "editorTI", "GET", "/api/w/ti/tree", "", http.StatusOK)
	if _, again := pending("editorTI"); again != "" {
		t.Errorf("still pending after accepting: %s", again)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM audit_log WHERE action = 'user.terms_accept' AND actor_id = ? AND meta_json LIKE ?`,
		f.users["editorTI"], `%`+rev+`%`); n != 1 {
		t.Errorf("audit events = %d", n)
	}

	// El superadmin también las acepta; un texto nuevo se pide de nuevo.
	f.expect(t, "super", "POST", "/api/me/terms", `{"rev":"`+rev+`"}`, http.StatusNoContent)
	f.expect(t, "super", "PATCH", "/api/admin/site", `{"terms":"Versión 2."}`, http.StatusOK)
	if _, rev2 := pending("editorTI"); rev2 == "" || rev2 == rev {
		t.Errorf("new text, rev %q", rev2)
	}
}
