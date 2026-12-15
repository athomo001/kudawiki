package httpapi

import (
	"io"
	"net/http"

	"github.com/athomo001/kudawiki/internal/backups"
	"github.com/go-chi/chi/v5"
)

// Respaldos (SPEC §13.3, F8-B): la configuración del respaldo diario, la lista, "Respaldar
// ahora" y "Borrar todo", solo del superadmin. Respaldar y borrar tardan más que una petición:
// responden 202 y la pantalla vuelve a pedir el estado hasta que terminan.

func (a api) backupAdminRoutes(r chi.Router) {
	r.With(noStore).Get("/backups", a.getBackups)
	// Cambiar el respaldo pide reautenticarse (QA-08), como borrar uno: bajar la retención borra
	// respaldos, y cambiar el destino S3 manda las copias a otro lado.
	r.With(a.requireReauth).Put("/backups/settings", a.putBackupSettings)
	r.Post("/backups", a.runBackup)
	// Borrar un respaldo quita una vuelta atrás: pide reautenticarse, como borrar todo.
	r.With(a.requireReauth).Delete("/backups/{name}", a.deleteBackup)
	// Bajar un respaldo (F8-B.7) también: trae todo el contenido sin cifrar. Un enlace del
	// navegador no puede abrir el diálogo de reautenticación, así que la pantalla pide antes el
	// respaldo con fetch (misma reautenticación; un HEAD no traería el código del error) y recién
	// entonces navega a la descarga.
	r.With(a.requireReauth, noStore).Get("/backups/{name}", a.checkBackupDownload)
	r.With(a.requireReauth, noStore).Get("/backups/{name}/download", a.downloadBackup)
	// Subir un respaldo reemplaza lo que se restaura después: pide reautenticarse. ?check=1 solo
	// mira la reautenticación, para que la pantalla abra el diálogo antes de mandar el archivo.
	r.With(a.requireReauth).Post("/backups/import", a.importBackup)
	// Restaurar reemplaza todo lo que hay: reautenticación, como borrar todo.
	r.With(a.requireReauth).Post("/backups/{name}/restore", a.restoreBackup)
	// Borrar todo pide reautenticarse (contraseña y segundo factor) y la frase escrita.
	r.With(a.requireReauth).Post("/reset", a.resetSite)
}

func (a api) getBackups(w http.ResponseWriter, r *http.Request) {
	s, err := a.Backups.State(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.json(w, http.StatusOK, s)
}

func (a api) putBackupSettings(w http.ResponseWriter, r *http.Request) {
	var p backups.Patch
	if !a.decode(w, r, &p) {
		return
	}
	s, err := a.Backups.Update(r.Context(), currentUser(r).ID, p)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.json(w, http.StatusOK, s)
}

func (a api) runBackup(w http.ResponseWriter, r *http.Request) {
	if err := a.Backups.RunNow(r.Context()); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (a api) deleteBackup(w http.ResponseWriter, r *http.Request) {
	if err := a.Backups.Delete(r.Context(), chi.URLParam(r, "name")); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a api) checkBackupDownload(w http.ResponseWriter, r *http.Request) {
	e, err := a.Backups.Find(chi.URLParam(r, "name"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.json(w, http.StatusOK, e)
}

// downloadBackup manda el archivo tal cual; ServeContent atiende Range, así una descarga
// cortada se puede retomar.
func (a api) downloadBackup(w http.ResponseWriter, r *http.Request) {
	f, e, err := a.Backups.Download(r.Context(), chi.URLParam(r, "name"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+e.Name+`"`) // el nombre ya es nuestro: sin comillas ni rutas
	// Un respaldo grande tarda más que WriteTimeout en bajar (QA-02).
	http.ServeContent(streaming(w), r, e.Name, e.CreatedAt, f)
}

// importBackup recibe el archivo como el campo "file", sin tope: un respaldo pesa lo que la wiki.
func (a api) importBackup(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("check") == "1" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	streamingBody(w, r) // un respaldo grande tarda más que ReadTimeout (QA-02)
	mr, err := r.MultipartReader()
	if err != nil {
		a.error(w, r, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	for {
		p, err := mr.NextPart()
		if err != nil {
			a.error(w, r, http.StatusBadRequest, "invalid_request", nil)
			return
		}
		if p.FormName() != "file" {
			continue
		}
		e, err := a.Backups.Import(r.Context(), p)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		a.json(w, http.StatusCreated, e)
		return
	}
}

// restoreBackup responde 202 y la wiki se reinicia: la pantalla espera a que vuelva. Para un
// respaldo de otra instalación llega su master.key como el campo "master_key" (multipart): se lee
// a memoria, con tope, y no se escribe en ningún lado.
func (a api) restoreBackup(w http.ResponseWriter, r *http.Request) {
	var otherKey []byte
	if mr, err := r.MultipartReader(); err == nil {
		for {
			p, err := mr.NextPart()
			if err != nil {
				break
			}
			if p.FormName() == "master_key" {
				if otherKey, err = io.ReadAll(io.LimitReader(p, 1024)); err != nil {
					a.fail(w, r, err)
					return
				}
				break
			}
		}
	}
	if err := a.Backups.Restore(r.Context(), chi.URLParam(r, "name"), otherKey); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// resetSite deja solo la cuenta de quien lo pide: nunca otra, para que nadie quede afuera de su
// propia instalación.
func (a api) resetSite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirm string `json:"confirm"`
		Config  bool   `json:"config"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	if err := a.Backups.Reset(r.Context(), currentUser(r).ID, body.Confirm, body.Config); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
