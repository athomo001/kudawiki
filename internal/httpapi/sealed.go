package httpapi

import (
	"bytes"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/athomo001/kudawiki/internal/repo"
	"github.com/athomo001/kudawiki/internal/sealed"
	"github.com/athomo001/kudawiki/internal/wiki"
	"github.com/go-chi/chi/v5"
)

// Documentos sellados (SPEC §6, §14). En el área: listar los que quien pide ve (para su árbol) y
// sellar uno nuevo. Fuera del área, por id: quien lo abre puede no ser miembro (las
// personas con acceso, F7.2), así que la regla de quién lo ve está en repo, no en el
// Scope (ADR-0011). Nada de esto se guarda en la cache HTTP (§6).
func (a api) sealedAreaRoutes(r chi.Router) {
	r.Get("/sealed", a.sealedInArea)
	r.With(a.requireRank(repo.RoleRank("editor"))).Post("/sealed", a.createSealed)
}

func (a api) sealedRoutes(r chi.Router) {
	r.Use(noStore)
	r.Get("/{id}", a.sealedDoc)
	r.Post("/{id}/unlock", a.unlockSealed)
	r.Put("/{id}", a.saveSealed)
	r.Post("/{id}/render", a.previewSealed)
	r.Get("/{id}/history", a.sealedHistory)
	r.Delete("/{id}", a.deleteSealed)
	r.Get("/{id}/grants", a.sealedGrants)
	r.Post("/{id}/grants", a.grantSealed)
	r.Delete("/{id}/grants/{user_id}", a.revokeSealed)
	r.Post("/{id}/files", a.uploadSealedFile)
	r.Get("/{id}/files/{file_id}", a.sealedFile)
}

// vaultRoutes son de cada persona (§14.4): su bóveda y sus sellados de todas las áreas.
func (a api) vaultRoutes(r chi.Router) {
	r.With(noStore).Get("/me/sealed", a.mySealed)
	r.Post("/me/vault", a.setVault)
}

// noStore: ni el navegador ni un proxy guardan lo que sale de un sellado (§6, §17).
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func sessionOf(r *http.Request) string {
	c, _ := r.Cookie(sessionCookie) // requireSession ya comprobó que está
	return sealed.Session(c.Value)
}

func (a api) sealedInArea(w http.ResponseWriter, r *http.Request) {
	list, err := a.Sealed.InArea(r.Context(), scopeOf(r), currentUser(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(list))
	for i, s := range list {
		out[i] = map[string]any{"id": s.ID, "slug": s.Slug, "author": s.Author, "mine": s.Mine}
	}
	w.Header().Set("Cache-Control", "no-store")
	a.json(w, http.StatusOK, out)
}

func (a api) createSealed(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Slug     string `json:"slug"`
		Title    string `json:"title"`
		Markdown string `json:"markdown"`
		Password string `json:"password"`
		Session  bool   `json:"session"` // se abre con la sesión del autor, sin contraseña (§6.2)
	}
	if !a.decode(w, r, &in) {
		return
	}
	id, err := a.Sealed.Create(r.Context(), scopeOf(r), currentUser(r).ID, sessionOf(r), strings.TrimSpace(in.Slug), in.Password, in.Session,
		sealed.Content{Title: in.Title, Markdown: in.Markdown})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.json(w, http.StatusCreated, map[string]string{"id": id})
}

// sealedDoc es el documento: cerrado, solo lo que hace falta para pedir que se abra; abierto,
// la revisión vigente descifrada y dibujada.
func (a api) sealedDoc(w http.ResponseWriter, r *http.Request) {
	u, id := currentUser(r), chi.URLParam(r, "id")
	d, open, err := a.Sealed.Doc(r.Context(), u, sessionOf(r), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := map[string]any{"id": d.ID, "slug": d.Slug, "area": map[string]any{"slug": d.WsSlug, "name": d.WsName, "personal": d.Personal},
		"author": d.Author, "is_author": d.IsAuthor, "locked": !open, "grant": d.Grant, "has_vault": u.HasVault, "has_password": d.HasPassword}
	if !open {
		a.json(w, http.StatusOK, out)
		return
	}
	rev, _ := strconv.Atoi(r.URL.Query().Get("revision"))
	v, err := a.Sealed.Read(r.Context(), u, sessionOf(r), id, rev)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	html, toc, err := wiki.Render(v.Content.Markdown, sealedOptions(d))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out["title"], out["markdown"], out["html"], out["toc"] = v.Content.Title, v.Content.Markdown, html, toc
	out["revision"], out["current_revision"], out["can_edit"] = v.Revision.Number, d.Revision, v.CanEdit
	out["updated_by"], out["updated_at"] = v.Revision.CreatedBy, v.Revision.CreatedAt
	a.json(w, http.StatusOK, out)
}

// sealedOptions: quien lo abre puede no ser del área, y sus [[enlaces]] van como texto.
func sealedOptions(d repo.SealedDoc) wiki.Options {
	if d.IsAuthor && d.IsMember {
		return wiki.Options{Base: "/w/" + d.WsSlug}
	}
	return wiki.Options{LinksAsText: true}
}

// previewSealed es la vista previa del editor, con el documento abierto: quien lo recibió puede no
// ser del área y no llega a /w/{ws}/render. No guarda nada.
func (a api) previewSealed(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Markdown string `json:"markdown"`
	}
	if !a.decode(w, r, &in) {
		return
	}
	d, open, err := a.Sealed.Doc(r.Context(), currentUser(r), sessionOf(r), chi.URLParam(r, "id"))
	if err == nil && !open {
		err = sealed.ErrLocked
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	opts := sealedOptions(d)
	opts.SourceLines = true // para desplazar juntas las dos columnas (§4.2)
	html, _, err := wiki.Render(in.Markdown, opts)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.json(w, http.StatusOK, map[string]string{"html": html})
}

// unlockSealed abre el documento en esta sesión: con su contraseña, o con la clave de bóveda de
// quien lo recibió (§6.2). El que se abre con la sesión de su autor no pasa por aquí.
func (a api) unlockSealed(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
		VaultKey string `json:"vault_key"`
	}
	if !a.decode(w, r, &in) {
		return
	}
	u, id, session := currentUser(r), chi.URLParam(r, "id"), sessionOf(r)
	var err error
	if in.VaultKey != "" {
		err = a.Sealed.UnlockVault(r.Context(), u, session, id, in.VaultKey)
	} else {
		err = a.Sealed.UnlockPassword(r.Context(), u, session, id, in.Password)
	}
	var limited sealed.RateLimitedError
	if errors.As(err, &limited) {
		w.Header().Set("Retry-After", strconv.Itoa(int(limited.RetryAfter.Seconds())+1))
		a.error(w, r, http.StatusTooManyRequests, "rate_limited", nil)
		return
	}
	a.noContent(w, r, err)
}

func (a api) saveSealed(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title        string `json:"title"`
		Markdown     string `json:"markdown"`
		BaseRevision int    `json:"base_revision"`
	}
	if !a.decode(w, r, &in) {
		return
	}
	n, err := a.Sealed.Save(r.Context(), currentUser(r), sessionOf(r), chi.URLParam(r, "id"), in.BaseRevision,
		sealed.Content{Title: in.Title, Markdown: in.Markdown})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.json(w, http.StatusOK, map[string]int{"revision": n})
}

func (a api) sealedHistory(w http.ResponseWriter, r *http.Request) {
	list, err := a.Sealed.History(r.Context(), currentUser(r), sessionOf(r), chi.URLParam(r, "id"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(list))
	for i, rev := range list {
		out[i] = map[string]any{"revision": rev.Number, "author": rev.CreatedBy, "created_at": rev.CreatedAt}
	}
	a.json(w, http.StatusOK, out)
}

func (a api) deleteSealed(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Confirm string `json:"confirm"`
	}
	if !a.decode(w, r, &in) {
		return
	}
	a.noContent(w, r, a.Sealed.Delete(r.Context(), currentUser(r), chi.URLParam(r, "id"), in.Confirm))
}

// sealedGrants son los accesos dados: solo para el autor (§6.1).
func (a api) sealedGrants(w http.ResponseWriter, r *http.Request) {
	list, err := a.Sealed.Grants(r.Context(), currentUser(r), chi.URLParam(r, "id"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(list))
	for i, g := range list {
		out[i] = map[string]any{"user_id": g.UserID, "full_name": g.Name, "email": g.Email, "permission": g.Permission, "created_at": g.CreatedAt}
	}
	a.json(w, http.StatusOK, out)
}

func (a api) grantSealed(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email      string `json:"email"`
		Permission string `json:"permission"`
	}
	if !a.decode(w, r, &in) {
		return
	}
	a.noContent(w, r, a.Sealed.Grant(r.Context(), currentUser(r), sessionOf(r), chi.URLParam(r, "id"), in.Email, in.Permission))
}

func (a api) revokeSealed(w http.ResponseWriter, r *http.Request) {
	a.noContent(w, r, a.Sealed.Revoke(r.Context(), currentUser(r), chi.URLParam(r, "id"), chi.URLParam(r, "user_id")))
}

func (a api) mySealed(w http.ResponseWriter, r *http.Request) {
	list, err := a.Sealed.Mine(r.Context(), currentUser(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(list))
	for i, m := range list {
		out[i] = map[string]any{"id": m.ID, "slug": m.Slug, "area": map[string]any{"slug": m.WsSlug, "name": m.WsName, "personal": m.Personal},
			"author": m.Author, "access": m.Access, "updated_at": m.UpdatedAt}
	}
	a.json(w, http.StatusOK, out)
}

// setVault crea o reemplaza la clave de bóveda, con la sesión reautenticada: con una sesión
// robada se podría poner una propia antes que la persona, o borrarle lo compartido (§6.3, §8.2).
func (a api) setVault(w http.ResponseWriter, r *http.Request) {
	var in struct {
		VaultKey string `json:"vault_key"`
	}
	if !a.decode(w, r, &in) || !a.reauthenticated(w, r) {
		return
	}
	lost, err := a.Sealed.SetVault(r.Context(), currentUser(r), in.VaultKey)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.json(w, http.StatusOK, map[string]int64{"lost": lost})
}

// uploadSealedFile adjunta un archivo a un sellado abierto con permiso de edición (F7.6). Responde
// la dirección para el Markdown, que solo sirve con el documento abierto.
func (a api) uploadSealedFile(w http.ResponseWriter, r *http.Request) {
	streamingBody(w, r) // puede tardar más que ReadTimeout (QA-02)
	mr, err := r.MultipartReader()
	if err != nil {
		a.error(w, r, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	for {
		part, err := mr.NextPart()
		if err != nil { // io.EOF incluido: no vino el campo "file"
			a.error(w, r, http.StatusBadRequest, "invalid_request", nil)
			return
		}
		if part.FormName() != "file" {
			continue
		}
		id := chi.URLParam(r, "id")
		f, err := a.Sealed.AddFile(r.Context(), currentUser(r), sessionOf(r), id, part.FileName(), part)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		a.json(w, http.StatusCreated, map[string]string{"id": f.ID, "name": f.Name, "mime": f.Mime, "url": sealed.FileURL(id, f.ID)})
		return
	}
}

// sealedFile entrega un archivo descifrado, con las reglas de la media del área (las imágenes se
// ven, lo demás se descarga, nada se ejecuta) y sin cache: sealedRoutes pone no-store (§6).
func (a api) sealedFile(w http.ResponseWriter, r *http.Request) {
	f, data, err := a.Sealed.OpenFile(r.Context(), currentUser(r), sessionOf(r), chi.URLParam(r, "id"), chi.URLParam(r, "file_id"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	disposition := "attachment"
	if strings.HasPrefix(f.Mime, "image/") {
		disposition = "inline"
	}
	h := w.Header()
	h.Set("Content-Type", f.Mime)
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.Name}))
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	http.ServeContent(w, r, "", f.CreatedAt, bytes.NewReader(data))
}
