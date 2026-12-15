package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// TestSealed recorre los sellados de §6 con personas reales: sellar, quién sabe que existe (el
// 404 uniforme para el resto, admins incluidos), abrir con la contraseña, guardar, rutas aparte de
// las páginas, el borrado definitivo, y que el texto nunca quede en claro.
func TestSealed(t *testing.T) {
	f := newFixture(t)
	const pass = "una clave bien larga"
	create := func(slug string, code int) string {
		t.Helper()
		var out struct{ ID string }
		json.Unmarshal([]byte(f.expect(t, "editorTI", "POST", "/api/w/ti/sealed",
			`{"slug":"`+slug+`","title":"kwsellado","markdown":"kwsellado: la clave del router","password":"`+pass+`"}`, code)), &out)
		return out.ID
	}
	create("../fuera", http.StatusUnprocessableEntity)
	f.expect(t, "editorTI", "POST", "/api/w/ti/sealed", `{"slug":"legal/contrato","title":"x","markdown":"x","password":"corta"}`, http.StatusUnprocessableEntity)
	f.expect(t, "viewerTI", "POST", "/api/w/ti/sealed", `{"slug":"legal/contrato","title":"x","markdown":"x","password":"`+pass+`"}`, http.StatusNotFound)
	id := create("legal/contrato", http.StatusCreated)
	doc := "/api/sealed/" + id

	// Quien lo crea lo deja abierto en su sesión; nada de eso se guarda en la cache HTTP.
	w := f.do("editorTI", "GET", doc, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "la clave del router") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("author view: %d %q %s", w.Code, w.Header().Get("Cache-Control"), w.Body)
	}

	// Solo el autor sabe que existe: para el resto, también el admin del área y el superadmin, el
	// 404 de siempre, aunque tengan la contraseña.
	for _, who := range []string{"viewerTI", "adminTI", "super", "adminFin", "outsider"} {
		for _, req := range []struct{ method, path, body string }{
			{"GET", doc, ""}, {"POST", doc + "/unlock", `{"password":"` + pass + `"}`}, {"PUT", doc, `{"title":"x","markdown":"x","base_revision":1}`},
			{"POST", doc + "/render", `{"markdown":"x"}`}, {"GET", doc + "/history", ""}, {"DELETE", doc, `{"confirm":"BORRAR"}`},
		} {
			f.expect(t, who, req.method, req.path, req.body, http.StatusNotFound)
		}
	}
	for _, who := range []string{"viewerTI", "adminTI"} {
		if got := f.expect(t, who, "GET", "/api/w/ti/sealed", "", http.StatusOK); strings.TrimSpace(got) != "[]" {
			t.Errorf("%s menu: %s", who, got)
		}
	}
	if got := f.expect(t, "editorTI", "GET", "/api/w/ti/sealed", "", http.StatusOK); !strings.Contains(got, `"slug":"legal/contrato"`) || !strings.Contains(got, `"mine":true`) {
		t.Errorf("author menu: %s", got)
	}
	// La llave maestra no lo abre: no hay una DEK envuelta con ella (§6.2).
	if n := f.count(t, `SELECT COUNT(*) FROM sealed_keys WHERE holder_type = 'master' AND page_id = ?`, id); n != 0 {
		t.Error("a document with a password keeps a master key copy")
	}

	// Otra sesión de la misma persona lo ve cerrado; también tras 15 minutos sin usarlo.
	own := f.cookies["editorTI"]
	f.cookies["editorTI"] = f.do("", "POST", "/api/auth/login", `{"email":"editorTI@empresa.cl","password":"`+password+`"}`).Result().Cookies()[0]
	if got := f.expect(t, "editorTI", "GET", doc, "", http.StatusOK); !strings.Contains(got, `"locked":true`) || strings.Contains(got, "kwsellado") {
		t.Errorf("other session: %s", got)
	}
	f.cookies["editorTI"] = own
	*f.clock = f.clock.Add(16 * time.Minute)
	f.expect(t, "editorTI", "PUT", doc, `{"title":"kwsellado","markdown":"v2","base_revision":1}`, http.StatusLocked)
	f.expect(t, "editorTI", "POST", doc+"/render", `{"markdown":"x"}`, http.StatusLocked)
	f.expect(t, "editorTI", "POST", doc+"/unlock", `{"password":"`+pass+`"}`, http.StatusNoContent)

	// La vista previa del editor, con las líneas para desplazar las dos columnas; no guarda nada.
	if got := f.expect(t, "editorTI", "POST", doc+"/render", `{"markdown":"**hola**"}`, http.StatusOK); !strings.Contains(got, "data-line") || !strings.Contains(got, "hola") {
		t.Errorf("preview: %s", got)
	}

	// Guardar: sin propuestas, con la revisión de base para no pisar a nadie.
	f.expect(t, "editorTI", "PUT", doc, `{"title":"kwsellado","markdown":"kwsellado v2","base_revision":1}`, http.StatusOK)
	f.expect(t, "editorTI", "PUT", doc, `{"title":"kwsellado","markdown":"v3","base_revision":1}`, http.StatusConflict)
	if got := f.expect(t, "editorTI", "GET", doc+"/history", "", http.StatusOK); strings.Count(got, `"revision"`) != 2 {
		t.Errorf("history: %s", got)
	}
	if got := f.expect(t, "editorTI", "GET", doc+"?revision=1", "", http.StatusOK); !strings.Contains(got, "la clave del router") {
		t.Errorf("old revision: %s", got)
	}

	// La contraseña tiene tope de intentos.
	for range 5 {
		f.expect(t, "editorTI", "POST", doc+"/unlock", `{"password":"no es esta"}`, http.StatusUnprocessableEntity)
	}
	if w := f.do("editorTI", "POST", doc+"/unlock", `{"password":"`+pass+`"}`); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Errorf("rate limit: %d %v", w.Code, w.Header())
	}

	// Las rutas de los sellados van aparte de las páginas y por persona: solo choca una propia.
	f.expect(t, "adminTI", "PUT", "/api/w/ti/pages/legal/contrato", `{"title":"x","markdown":"x","base_revision":0}`, http.StatusNoContent)
	f.expect(t, "adminTI", "POST", "/api/w/ti/sealed", `{"slug":"legal/contrato","title":"x","markdown":"x","password":"`+pass+`"}`, http.StatusCreated)
	create("legal/contrato", http.StatusConflict)

	// Borrar para siempre pide escribir BORRAR. A los admins no se les avisa: no sabían que existía.
	f.expect(t, "editorTI", "DELETE", doc, `{"confirm":"borrar esto"}`, http.StatusUnprocessableEntity)
	f.expect(t, "editorTI", "DELETE", doc, `{"confirm":"BORRAR"}`, http.StatusNoContent)
	f.expect(t, "editorTI", "GET", doc, "", http.StatusNotFound)
	f.expect(t, "adminTI", "GET", doc, "", http.StatusNotFound)
	if got := f.expect(t, "adminTI", "GET", "/api/me/notifications", "", http.StatusOK); strings.Contains(got, "sealed_purged") {
		t.Errorf("purge notice: %s", got)
	}
	var left int
	f.db.Read.QueryRow(`SELECT (SELECT COUNT(*) FROM sealed_keys WHERE page_id = ?1) + (SELECT COUNT(*) FROM sealed_revisions WHERE page_id = ?1)`, id).Scan(&left)
	if left != 0 {
		t.Errorf("%d rows left after purge", left)
	}

	// El texto nunca queda en claro: ni en la BD, ni en su WAL, ni en los avisos o la auditoría.
	var file string
	f.db.Read.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&file)
	for _, p := range []string{file, file + "-wal"} {
		if b, err := os.ReadFile(p); err == nil && bytes.Contains(b, []byte("kwsellado")) {
			t.Errorf("plaintext found in %s", p)
		}
	}
}

// TestSealedSession es un sellado que se abre con la sesión del autor, sin contraseña (§6.2): para
// él está siempre abierto, en cualquiera de sus sesiones; para el resto tampoco existe.
func TestSealedSession(t *testing.T) {
	f := newFixture(t)
	f.expect(t, "editorTI", "POST", "/api/w/ti/sealed", `{"slug":"notas/hoy","title":"x","markdown":"x","session":true,"password":"una clave bien larga"}`, http.StatusUnprocessableEntity)
	var out struct{ ID string }
	json.Unmarshal([]byte(f.expect(t, "editorTI", "POST", "/api/w/ti/sealed",
		`{"slug":"notas/hoy","title":"kwsesion","markdown":"kwsesion texto","session":true}`, http.StatusCreated)), &out)
	doc := "/api/sealed/" + out.ID

	// Otra sesión, y pasados los 15 minutos: abre, guarda y adjunta sin pedir nada.
	f.cookies["editorTI"] = f.do("", "POST", "/api/auth/login", `{"email":"editorTI@empresa.cl","password":"`+password+`"}`).Result().Cookies()[0]
	if got := f.expect(t, "editorTI", "GET", doc, "", http.StatusOK); !strings.Contains(got, "kwsesion texto") || !strings.Contains(got, `"has_password":false`) {
		t.Errorf("author view: %s", got)
	}
	*f.clock = f.clock.Add(16 * time.Minute)
	f.expect(t, "editorTI", "PUT", doc, `{"title":"kwsesion","markdown":"kwsesion v2","base_revision":1}`, http.StatusOK)
	*f.clock = f.clock.Add(16 * time.Minute)
	f.attach(t, "editorTI", doc, "nota.txt", []byte("hola"))

	f.reauth(t, "super")
	for _, who := range []string{"viewerTI", "adminTI", "super", "outsider"} {
		f.expect(t, who, "GET", doc, "", http.StatusNotFound)
		f.expect(t, who, "POST", doc+"/unlock", `{"password":""}`, http.StatusNotFound)
		f.expect(t, who, "DELETE", doc, `{"confirm":"BORRAR"}`, http.StatusNotFound)
	}

	// A quien se lo comparten no le sirve su sesión: lo abre con su clave de bóveda.
	f.reauth(t, "adminTI")
	f.expect(t, "adminTI", "POST", "/api/me/vault", `{"vault_key":"mi clave de bóveda"}`, http.StatusOK)
	f.expect(t, "editorTI", "POST", doc+"/grants", `{"email":"adminTI@empresa.cl","permission":"read"}`, http.StatusNoContent)
	if got := f.expect(t, "adminTI", "GET", doc, "", http.StatusOK); !strings.Contains(got, `"locked":true`) || strings.Contains(got, "kwsesion") {
		t.Errorf("grantee locked view: %s", got)
	}
	if got := f.expect(t, "adminTI", "GET", "/api/w/ti/sealed", "", http.StatusOK); !strings.Contains(got, `"mine":false`) {
		t.Errorf("grantee menu: %s", got)
	}
	f.expect(t, "adminTI", "POST", doc+"/unlock", `{"password":""}`, http.StatusUnprocessableEntity)
	f.expect(t, "adminTI", "POST", doc+"/unlock", `{"vault_key":"mi clave de bóveda"}`, http.StatusNoContent)
}

// TestSealedOffboarding es lo de los sellados en la baja (§8.4): se borran para siempre, los de las
// áreas y los del espacio personal, con sus archivos, y no pasan a nadie. Quitar a alguien de un
// área le cierra sus sellados de ahí, que tampoco pasan a nadie.
func TestSealedOffboarding(t *testing.T) {
	f := newFixture(t)
	const pass = "una clave bien larga"
	create := func(ws, slug string) string {
		t.Helper()
		var out struct{ ID string }
		json.Unmarshal([]byte(f.expect(t, "editorTI", "POST", "/api/w/"+ws+"/sealed",
			`{"slug":"`+slug+`","title":"kwsellado","markdown":"kwsellado del área","password":"`+pass+`"}`, http.StatusCreated)), &out)
		f.attach(t, "editorTI", "/api/sealed/"+out.ID, "a.txt", []byte("hola"))
		return out.ID
	}
	area := create("ti", "legal/contrato")
	create(f.personalSlug(t, "editorTI"), "mio")
	f.expect(t, "adminTI", "POST", "/api/w/ti/sealed", `{"slug":"de-admin","title":"x","markdown":"x","password":"`+pass+`"}`, http.StatusCreated)
	if n := len(f.encFiles(t)); n != 2 {
		t.Fatalf("%d sealed files, want 2", n)
	}

	plan := "/api/admin/users/" + f.users["editorTI"] + "/offboarding"
	f.reauth(t, "super")
	if got := f.expect(t, "super", "GET", plan, "", http.StatusOK); !strings.Contains(got, `"sealed":1`) || !strings.Contains(got, `"personal_sealed":1`) {
		t.Fatalf("plan: %s", got)
	}
	if got := f.expect(t, "super", "POST", plan, `{"now":true}`, http.StatusOK); !strings.Contains(got, `"sealed":1`) || !strings.Contains(got, `"personal_sealed":1`) {
		t.Fatalf("offboarding: %s", got)
	}
	f.expect(t, "adminTI", "GET", "/api/sealed/"+area, "", http.StatusNotFound)
	if n := f.count(t, `SELECT COUNT(*) FROM sealed_pages WHERE slug <> ?`, "de-admin"); n != 0 {
		t.Errorf("%d sealed documents survived the offboarding", n)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM sealed_pages WHERE slug = ?`, "de-admin"); n != 1 {
		t.Error("the offboarding deleted a document of someone else")
	}
	if encs := f.encFiles(t); len(encs) != 0 {
		t.Errorf("sealed files left: %v", encs)
	}

	// Un autor que sale del área deja de verlo, como cualquier otra persona sin membresía (§3.3).
	members := "/api/admin/workspaces/" + wsID(t, f, "ti") + "/members"
	f.expect(t, "super", "POST", members, `{"email":"viewerTI@empresa.cl","role":"editor"}`, http.StatusNoContent)
	f.expect(t, "viewerTI", "POST", "/api/w/ti/sealed", `{"slug":"de-viewer","title":"x","markdown":"x","password":"`+pass+`"}`, http.StatusCreated)
	var mine string
	f.db.Read.QueryRow(`SELECT id FROM sealed_pages WHERE slug = 'de-viewer'`).Scan(&mine)
	f.expect(t, "super", "DELETE", members+"/"+f.users["viewerTI"], "", http.StatusNoContent)
	f.expect(t, "viewerTI", "GET", "/api/sealed/"+mine, "", http.StatusNotFound)
	f.expect(t, "adminTI", "GET", "/api/sealed/"+mine, "", http.StatusNotFound)
}

// TestSealedGrants son la bóveda y los accesos de §6.1–§6.3: solo el autor los
// da, a personas de cualquier área que tengan bóveda; quien lo recibe lo abre con su clave de
// bóveda y con el permiso dado; quitarlo lo cierra en el acto. Poner una bóveda nueva pierde lo
// compartido con la anterior.
func TestSealedGrants(t *testing.T) {
	f := newFixture(t)
	const pass, vault = "una clave bien larga", "mi clave de bóveda"
	var out struct{ ID string }
	json.Unmarshal([]byte(f.expect(t, "editorTI", "POST", "/api/w/ti/sealed",
		`{"slug":"legal/contrato","title":"kwsellado","markdown":"kwsellado compartido","password":"`+pass+`"}`, http.StatusCreated)), &out)
	doc := "/api/sealed/" + out.ID
	grant := func(who, email, perm string, code int) {
		t.Helper()
		f.expect(t, who, "POST", doc+"/grants", `{"email":"`+email+`","permission":"`+perm+`"}`, code)
	}

	// La bóveda pide la sesión reautenticada y una clave de 6 caracteres o más, como la de un documento.
	f.expect(t, "adminFin", "POST", "/api/me/vault", `{"vault_key":"`+vault+`"}`, http.StatusUnauthorized)
	f.reauth(t, "adminFin")
	f.expect(t, "adminFin", "POST", "/api/me/vault", `{"vault_key":"corta"}`, http.StatusUnprocessableEntity)
	f.expect(t, "adminFin", "POST", "/api/me/vault", `{"vault_key":"justa6"}`, http.StatusOK)
	short := func(pw string) string {
		return `{"slug":"legal/corta","title":"x","markdown":"x","password":"` + pw + `"}`
	}
	f.expect(t, "editorTI", "POST", "/api/w/ti/sealed", short("corta"), http.StatusUnprocessableEntity)
	f.expect(t, "editorTI", "POST", "/api/w/ti/sealed", short("justa6"), http.StatusCreated)
	f.expect(t, "adminFin", "POST", "/api/me/vault", `{"vault_key":"`+vault+`"}`, http.StatusOK)
	if got := f.expect(t, "adminFin", "GET", "/api/auth/me", "", http.StatusOK); !strings.Contains(got, `"vault":true`) {
		t.Errorf("me: %s", got)
	}

	// Da acceso solo el autor; el resto, ni sabe que existe.
	for _, who := range []string{"viewerTI", "outsider", "adminFin", "adminTI", "super"} {
		f.expect(t, who, "GET", doc+"/grants", "", http.StatusNotFound)
		grant(who, "adminFin@empresa.cl", "read", http.StatusNotFound)
		f.expect(t, who, "DELETE", doc+"/grants/"+f.users["adminFin"], "", http.StatusNotFound)
	}
	grant("editorTI", "nadie@empresa.cl", "read", http.StatusUnprocessableEntity)
	grant("editorTI", "editorTI@empresa.cl", "read", http.StatusUnprocessableEntity)
	grant("editorTI", "adminFin@empresa.cl", "admin", http.StatusUnprocessableEntity)
	grant("editorTI", "viewerTI@empresa.cl", "read", http.StatusConflict) // sin bóveda
	grant("editorTI", "adminFin@empresa.cl", "read", http.StatusNoContent)
	if got := f.expect(t, "editorTI", "GET", doc+"/grants", "", http.StatusOK); !strings.Contains(got, `"email":"adminFin@empresa.cl"`) || !strings.Contains(got, `"permission":"read"`) {
		t.Errorf("grants: %s", got)
	}
	f.reauth(t, "super")

	// Quien lo recibe, de otra área, lo encuentra en "mis sellados" y lo abre con su bóveda.
	if got := f.expect(t, "adminFin", "GET", "/api/me/sealed", "", http.StatusOK); !strings.Contains(got, out.ID) || !strings.Contains(got, `"access":"read"`) {
		t.Errorf("my sealed: %s", got)
	}
	if got := f.expect(t, "adminFin", "GET", doc, "", http.StatusOK); !strings.Contains(got, `"locked":true`) || !strings.Contains(got, `"grant":"read"`) {
		t.Errorf("grantee locked view: %s", got)
	}
	f.expect(t, "adminFin", "POST", doc+"/unlock", `{"vault_key":"no es mi clave"}`, http.StatusUnprocessableEntity)
	f.expect(t, "adminFin", "POST", doc+"/unlock", `{"password":"`+pass+`"}`, http.StatusNoContent) // también la contraseña, si se la dieron
	*f.clock = f.clock.Add(16 * time.Minute)
	f.expect(t, "adminFin", "POST", doc+"/unlock", `{"vault_key":"`+vault+`"}`, http.StatusNoContent)
	if got := f.expect(t, "adminFin", "GET", doc, "", http.StatusOK); !strings.Contains(got, "kwsellado compartido") || !strings.Contains(got, `"can_edit":false`) {
		t.Errorf("grantee open view: %s", got)
	}
	f.expect(t, "adminFin", "PUT", doc, `{"title":"x","markdown":"x","base_revision":1}`, http.StatusConflict)
	f.expect(t, "adminFin", "DELETE", doc, `{"confirm":"BORRAR"}`, http.StatusConflict)
	f.expect(t, "adminFin", "GET", doc+"/grants", "", http.StatusConflict)

	// Cambiarle el permiso lo cierra; abierto de nuevo, edita. Dar acceso pide tenerlo abierto.
	grant("editorTI", "adminFin@empresa.cl", "edit", http.StatusLocked) // pasaron los 15 minutos
	f.expect(t, "editorTI", "POST", doc+"/unlock", `{"password":"`+pass+`"}`, http.StatusNoContent)
	grant("editorTI", "adminFin@empresa.cl", "edit", http.StatusNoContent)
	f.expect(t, "adminFin", "PUT", doc, `{"title":"kwsellado","markdown":"de Finanzas","base_revision":1}`, http.StatusLocked)
	f.expect(t, "adminFin", "POST", doc+"/unlock", `{"vault_key":"`+vault+`"}`, http.StatusNoContent)
	f.expect(t, "adminFin", "PUT", doc, `{"title":"kwsellado","markdown":"de Finanzas","base_revision":1}`, http.StatusOK)

	// Quitarlo: deja de existir para esa persona en el acto, aunque lo tuviera abierto.
	f.expect(t, "editorTI", "DELETE", doc+"/grants/"+f.users["adminFin"], "", http.StatusNoContent)
	f.expect(t, "editorTI", "DELETE", doc+"/grants/"+f.users["adminFin"], "", http.StatusNotFound)
	f.expect(t, "adminFin", "GET", doc, "", http.StatusNotFound)
	if got := f.expect(t, "adminFin", "GET", "/api/me/sealed", "", http.StatusOK); strings.TrimSpace(got) != "[]" {
		t.Errorf("my sealed after revoke: %s", got)
	}

	// Una bóveda nueva (la anterior se olvidó) pierde lo compartido: hay que volver a compartirlo.
	grant("editorTI", "adminFin@empresa.cl", "read", http.StatusNoContent)
	f.reauth(t, "adminFin")
	if got := f.expect(t, "adminFin", "POST", "/api/me/vault", `{"vault_key":"otra clave de bóveda"}`, http.StatusOK); !strings.Contains(got, `"lost":1`) {
		t.Errorf("rotate: %s", got)
	}
	f.expect(t, "adminFin", "GET", doc, "", http.StatusNotFound)
	grant("editorTI", "adminFin@empresa.cl", "read", http.StatusNoContent)
	f.expect(t, "adminFin", "POST", doc+"/unlock", `{"vault_key":"otra clave de bóveda"}`, http.StatusNoContent)

	// La baja de quien recibió el acceso borra su DEK envuelta y su bóveda (§8.4).
	f.expect(t, "super", "POST", "/api/admin/workspaces/"+wsID(t, f, "finanzas")+"/members", `{"email":"outsider@empresa.cl","role":"admin"}`, http.StatusNoContent)
	f.expect(t, "super", "POST", "/api/admin/users/"+f.users["adminFin"]+"/offboarding", `{"now":true}`, http.StatusOK)
	if n := f.count(t, `SELECT COUNT(*) FROM sealed_keys WHERE holder_user_id = ?`, f.users["adminFin"]); n != 0 {
		t.Error("the grant of the person who left survived")
	}
	if n := f.count(t, `SELECT COUNT(*) FROM users WHERE id = ? AND vault_pubkey IS NOT NULL`, f.users["adminFin"]); n != 0 {
		t.Error("the vault of the person who left survived")
	}
}
