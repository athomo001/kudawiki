// Package httpapi traduce HTTP ↔ dominio: sin reglas de negocio ni SQL (SPEC §16.2).
// Las lecturas sin reglas van directo a repo; lo que tiene reglas pasa por su servicio.
package httpapi

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/athomo001/kudawiki/internal/accessreview"
	"github.com/athomo001/kudawiki/internal/areaio"
	"github.com/athomo001/kudawiki/internal/database"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/athomo001/kudawiki/internal/audit"
	"github.com/athomo001/kudawiki/internal/auth"
	"github.com/athomo001/kudawiki/internal/backups"
	"github.com/athomo001/kudawiki/internal/branding"
	"github.com/athomo001/kudawiki/internal/crypto"
	"github.com/athomo001/kudawiki/internal/health"
	"github.com/athomo001/kudawiki/internal/jobs"
	"github.com/athomo001/kudawiki/internal/ldap"
	"github.com/athomo001/kudawiki/internal/mail"
	"github.com/athomo001/kudawiki/internal/media"
	"github.com/athomo001/kudawiki/internal/metrics"
	"github.com/athomo001/kudawiki/internal/middleware"
	"github.com/athomo001/kudawiki/internal/notify"
	"github.com/athomo001/kudawiki/internal/offboarding"
	"github.com/athomo001/kudawiki/internal/personal"
	"github.com/athomo001/kudawiki/internal/presence"
	"github.com/athomo001/kudawiki/internal/proposals"
	"github.com/athomo001/kudawiki/internal/quiz"
	"github.com/athomo001/kudawiki/internal/reading"
	"github.com/athomo001/kudawiki/internal/repo"
	"github.com/athomo001/kudawiki/internal/sealed"
	"github.com/athomo001/kudawiki/internal/shares"
	"github.com/athomo001/kudawiki/internal/sponsor"
	"github.com/athomo001/kudawiki/internal/transfer"
	"github.com/athomo001/kudawiki/internal/wiki"
	"github.com/athomo001/kudawiki/internal/workspace"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
)

// Deps son los servicios de dominio que usan los handlers, con su tipo concreto: cada uno tiene
// una sola implementación y los tests arman los reales, así que una interfaz aquí no separaba
// nada (ADR-0008, revisión KQ-01).
type Deps struct {
	Auth       *auth.Service
	Workspaces *workspace.Service
	Wiki       *wiki.Service
	Proposals  *proposals.Service
	Shares     *shares.Service
	Sealed     *sealed.Service
	Media      *media.Service
	Branding   *branding.Service
	Mail       *mail.Service
	LDAP       *ldap.Service
	Notify     *notify.Service
	Drafts     *repo.Repo
	Personal   *personal.Service
	Reading    *reading.Service
	Quizzes    *quiz.Service
	// Offboarding es la baja de usuarios y el superadmin desde el panel (§8.4, B15).
	Offboarding *offboarding.Service
	// AccessReview es la revisión periódica de accesos (§21.2.7).
	AccessReview *accessreview.Service
	// Lifecycle es el ciclo de vida de un área (§3.5).
	Lifecycle *workspace.Lifecycle
	// Transfer es el traslado de páginas entre áreas (§4.13).
	Transfer *transfer.Service
	// AreaIO exporta e importa un área como Markdown (§13.8).
	AreaIO *areaio.Service
	// Backups es Administración → Respaldos (§13.3, F8-B).
	Backups *backups.Service
	// Sponsor es el botón de patrocinio de la barra superior.
	Sponsor *sponsor.Service
	// Metrics es /metrics (§13.5); nil si metrics.allow_cidrs está vacío.
	Metrics *metrics.Collector
	// RenderCache guarda el HTML de las páginas (§13.4, B11); nil, sin caché.
	RenderCache *wiki.RenderCache
	// Clock compara la hora con time.ntp_server (§21.2.5); sin servidor no hace nada.
	Clock    *health.Clock
	Presence *presence.Hub
	Audit    *audit.Recorder
	Read     *repo.Repo
	DB       *database.DB
	UI       fs.FS // contenido de ui/dist
	BaseURL  *url.URL
	// TrashRetention dice cuándo se purga lo que está en la papelera (SPEC §4.5).
	TrashRetention time.Duration
	// StorageDir es la carpeta de los archivos subidos: la salud la compara con la BD (§13.7).
	StorageDir string
	// RemindAfter es approval.remind_after_days: desde ahí la bandeja marca una propuesta como
	// "esperando hace N días" (§5.2, §5.3).
	RemindAfter time.Duration
	// TrustProxy: hay un proxy inverso delante (§21.2.1); ver middleware.Proxy.
	TrustProxy bool
	// RateLimit es el límite general de la API (§14.5); sin indicarlo, rige el de omisión.
	RateLimit middleware.Limit
	Log       *slog.Logger
}

type api struct{ Deps }

// New arma el router con el pipeline de SPEC §14.5.
func New(d Deps) http.Handler {
	a := api{d}
	limit := d.RateLimit
	if limit == (middleware.Limit{}) {
		limit = middleware.DefaultLimit
	}
	root := chi.NewRouter()
	root.Use(middleware.Proxy(d.TrustProxy, strings.TrimSuffix(d.BaseURL.String(), "/")), middleware.Log(d.Log),
		middleware.SecurityHeaders(d.BaseURL.Scheme == "https"))
	if d.Metrics != nil {
		root.Use(d.Metrics.Middleware)
	}
	// La baja en un clic (RFC 8058) la manda el servidor de correo, sin Origin: va fuera de la
	// protección CSRF y la autoriza la firma del enlace. El GET de la misma URL es la interfaz.
	root.With(middleware.RateLimit(limit, time.Now)).Post("/unsubscribe", a.unsubscribe)
	r := root.With(middleware.CSRF(d.BaseURL.Scheme+"://"+d.BaseURL.Host),
		chimw.GetHead) // HEAD responde como GET, sin cuerpo (HTTP)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/readyz", a.readyz)
	r.Get("/metrics", a.metrics)

	r.Route("/api", func(r chi.Router) {
		// La IP de quien pide va al contexto para la auditoría (§11.2); la sesión agrega quién es.
		// La IP y el navegador, también para la sesión que se abra (§8.2).
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Lo que responde la API es de quien tiene la sesión: que el navegador no lo guarde
				// (un equipo compartido, el botón Atrás después de salir). La media, la foto y los
				// logos ponen su propia política (§4.4, §15.1.3).
				w.Header().Set("Cache-Control", "no-store")
				ctx := audit.WithActor(r.Context(), audit.Actor{IP: clientIP(r)})
				next.ServeHTTP(w, r.WithContext(auth.WithClient(ctx, auth.Client{IP: clientIP(r), UserAgent: r.UserAgent()})))
			})
		})
		r.Use(middleware.RateLimit(limit, time.Now))
		r.Post("/auth/login", a.login)
		r.Post("/auth/totp", a.verifyTOTP)
		r.Post("/auth/passkey/begin", a.beginPasskeyLogin)
		r.Post("/auth/passkey/finish", a.finishPasskeyLogin)
		r.Post("/auth/invite/accept", a.acceptInvite)
		r.Post("/auth/password-reset", a.requestPasswordReset)
		r.Post("/auth/password-reset/complete", a.completePasswordReset)
		r.Get("/sponsor", a.sponsorStatus) // también en el login: mira la sesión por su cuenta
		r.Group(func(r chi.Router) {
			r.Use(a.requireSession)
			r.Post("/auth/logout", a.logout)
			r.Get("/auth/me", a.me)
			r.Post("/auth/reauth", a.reauth)
			r.Patch("/me", a.setPreferences)
			r.Post("/me/terms", a.acceptTerms)
			a.profileRoutes(r)
			a.totpRoutes(r)
			a.passkeyRoutes(r)
			a.sessionRoutes(r)
			a.notificationRoutes(r)
			a.vaultRoutes(r)
			a.homeRoutes(r)
			r.Route("/admin", a.adminRoutes)
			r.Route("/w/{ws}", a.areaRoutes)
			r.Route("/sealed", a.sealedRoutes)
		})
		r.NotFound(a.notFound)
	})

	r.Get("/_site/{name}", a.siteFile)
	// Con el POST de la baja en la misma ruta, chi no cae en /* para el GET: se declara aparte.
	r.Get("/unsubscribe", a.index)
	r.Get("/*", a.spa)
	return root
}

// readyz dice si la base responde. Con el directorio activo, suma su estado (§8.6.5): último
// login, última sincronización, último error (solo el código) y días al vencimiento del
// certificado. Un directorio caído no deja el servicio "no listo": las cuentas locales siguen
// entrando.
func (a api) readyz(w http.ResponseWriter, r *http.Request) {
	if err := a.DB.Ready(r.Context()); err != nil {
		a.error(w, r, http.StatusServiceUnavailable, "not_ready", err)
		return
	}
	out := map[string]any{"status": "ok"}
	// El detalle (errores de respaldo con rutas y buckets, estado del directorio) es para el
	// monitoreo, igual que /metrics: afuera de metrics.allow_cidrs solo el estado (revisión KW-06).
	if a.Metrics == nil || !a.Metrics.Allowed(clientIP(r)) {
		a.json(w, http.StatusOK, out)
		return
	}
	if st := a.LDAP.Status(r.Context(), false); st.Enabled {
		st.DebugUntil = nil // es del panel
		out["ldap"] = st
	}
	// El estado de los jobs (§13.5): informa, no cambia el 200; para alertar están /metrics y Salud.
	if b, ps, err := health.BackupChecks(r.Context(), a.Read, time.Now()); err == nil {
		checks := make([]string, len(ps))
		for i, p := range ps {
			checks[i] = p.Check
		}
		out["backups"] = map[string]any{"daily": b.Daily, "upload": b.Upload, "verify": b.Verify, "problems": checks}
	}
	if g, err := a.Read.Gauges(r.Context(), time.Now()); err == nil {
		out["email"] = map[string]int64{"pending": g.EmailPending}
	}
	if st, ok := a.Clock.State(r.Context()); ok {
		out["clock"] = st
	}
	a.json(w, http.StatusOK, out)
}

// spa sirve el frontend embebido; cualquier ruta que no sea un archivo devuelve index.html
// para que el router del cliente la resuelva.
func (a api) spa(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if f, err := fs.Stat(a.UI, name); err != nil || f.IsDir() || name == "" || name == "index.html" {
		a.index(w, r)
		return
	}
	h := w.Header()
	switch {
	case strings.HasPrefix(name, "assets/"):
		h.Set("Cache-Control", "public, max-age=31536000, immutable") // nombres con hash de Vite
		// El iframe de Mermaid tiene origen opaco y pide sus módulos en modo CORS. Es el bundle
		// público de la interfaz: no hay nada que proteger aquí.
		h.Set("Access-Control-Allow-Origin", "*")
	case strings.HasPrefix(name, "sandbox/"):
		h.Set("Cache-Control", "no-cache")
		// Mermaid necesita estilos en línea: solo esta página los tiene, aislada en un iframe
		// sin acceso a la sesión ni a la API; la CSP de la wiki sigue estricta (SPEC §4.10).
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; "+
			"img-src 'self' data:; font-src 'self'; frame-ancestors 'self'; sandbox allow-scripts")
	default:
		h.Set("Cache-Control", "no-cache")
	}
	// #nosec G703 -- FS embebido y de solo lectura de la UI; fs.ValidPath rechaza ".."
	http.ServeFileFS(w, r, a.UI, name)
}

// index entrega index.html con un nonce nuevo en cada respuesta: la CSP solo deja pasar los
// <style> que lo llevan, y la interfaz lo lee del <meta> para dárselo al editor.
func (a api) index(w http.ResponseWriter, r *http.Request) {
	page, err := fs.ReadFile(a.UI, "index.html")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	raw := make([]byte, 16)
	rand.Read(raw) // desde Go 1.24 nunca falla: sin aleatoriedad, el programa se detiene
	nonce := base64.RawStdEncoding.EncodeToString(raw)
	site, err := a.Branding.Site(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", middleware.CSP(nonce))
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store") // el nonce no se puede reusar desde una cache
	if r.URL.Path == "/reset" || r.URL.Path == "/invite" || r.URL.Path == "/unsubscribe" {
		h.Set("Referrer-Policy", "no-referrer") // las páginas que abren un enlace con token (§8.5.1, §12.1)
	}
	passwordMin, err := a.Auth.PasswordMin(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	page = brandPage(page, site, loginOptions{PasswordMin: passwordMin, PasswordReset: a.Auth.ResetAvailable(r.Context()), Passkeys: a.Auth.PasskeysAvailable(), Directory: a.LDAP.Available(r.Context()),
		PasswordHelpURL: a.LDAP.PasswordHelpURL(r.Context())}, nonce)
	w.Write(bytes.Replace(page, []byte("<head>"), []byte(`<head><meta name="csp-nonce" content="`+nonce+`">`), 1))
}

// decode limita el cuerpo y rechaza campos desconocidos.
func (a api) decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		a.error(w, r, http.StatusBadRequest, "invalid_request", nil)
		return false
	}
	return true
}

func (a api) json(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// notFound es la única respuesta para "no existe" y "no te corresponde" (SPEC §3.3).
func (a api) notFound(w http.ResponseWriter, r *http.Request) {
	a.error(w, r, http.StatusNotFound, "not_found", nil)
}

// error responde con el formato de SPEC §14; el código es estable y la UI lo traduce.
// El detalle interno solo va al log.
func (a api) error(w http.ResponseWriter, r *http.Request, status int, code string, err error) {
	if err != nil {
		a.Log.Error("request failed", "request_id", middleware.RequestID(r.Context()), "code", code, "err", err)
	}
	a.json(w, status, map[string]any{"error": map[string]string{"code": code, "message": http.StatusText(status)}})
}

// domainErrors: el texto de cada error de dominio es su código estable.
var domainErrors = map[error]int{
	auth.ErrInvalidCredentials:        http.StatusUnauthorized,
	auth.ErrDirectoryUnavailable:      http.StatusServiceUnavailable,
	auth.ErrPasswordExpired:           http.StatusUnauthorized,
	auth.ErrNoDirectoryAccess:         http.StatusForbidden,
	auth.ErrAccountConflict:           http.StatusConflict,
	auth.ErrDirectoryManaged:          http.StatusConflict,
	workspace.ErrManagedByDirectory:   http.StatusConflict,
	auth.ErrPasswordTooShort:          http.StatusUnprocessableEntity,
	auth.ErrPasswordCommon:            http.StatusUnprocessableEntity,
	auth.ErrInvalidPasswordMin:        http.StatusUnprocessableEntity,
	auth.ErrInvalidUser:               http.StatusUnprocessableEntity,
	auth.ErrEmailTaken:                http.StatusConflict,
	auth.ErrInvalidInvite:             http.StatusGone,
	auth.ErrInvalidReset:              http.StatusGone,
	auth.ErrSamePassword:              http.StatusUnprocessableEntity,
	auth.ErrNoLocalPassword:           http.StatusConflict,
	auth.ErrResetUnavailable:          http.StatusNotFound,
	auth.ErrNotInvited:                http.StatusConflict,
	auth.ErrInvalidPreferences:        http.StatusUnprocessableEntity,
	auth.ErrWrongPassword:             http.StatusUnprocessableEntity,
	auth.ErrAvatarTooLarge:            http.StatusRequestEntityTooLarge,
	auth.ErrAvatarType:                http.StatusUnsupportedMediaType,
	auth.ErrTOTPEnabled:               http.StatusConflict,
	auth.ErrTOTPNotStarted:            http.StatusConflict,
	auth.ErrTOTPRequired:              http.StatusConflict,
	auth.ErrInvalidCode:               http.StatusUnprocessableEntity,
	auth.ErrMFAExpired:                http.StatusUnauthorized,
	auth.ErrPasskeysUnavailable:       http.StatusConflict,
	auth.ErrPasskeyInvalid:            http.StatusUnprocessableEntity,
	auth.ErrInvalidPasskeyName:        http.StatusUnprocessableEntity,
	workspace.ErrInvalidArea:          http.StatusUnprocessableEntity,
	workspace.ErrSlugTaken:            http.StatusConflict,
	workspace.ErrInvalidStatus:        http.StatusUnprocessableEntity,
	workspace.ErrConfirmSlug:          http.StatusUnprocessableEntity,
	workspace.ErrDeletePending:        http.StatusConflict,
	transfer.ErrInvalid:               http.StatusUnprocessableEntity,
	transfer.ErrTaken:                 http.StatusConflict,
	repo.ErrChanged:                   http.StatusConflict,
	workspace.ErrInvalidRole:          http.StatusUnprocessableEntity,
	workspace.ErrUserNotFound:         http.StatusUnprocessableEntity,
	workspace.ErrForbidden:            http.StatusForbidden,
	wiki.ErrInvalidPage:               http.StatusUnprocessableEntity,
	wiki.ErrInvalidInfo:               http.StatusUnprocessableEntity,
	wiki.ErrConflict:                  http.StatusConflict,
	wiki.ErrPathUnavailable:           http.StatusConflict,
	wiki.ErrSecretInHeading:           http.StatusUnprocessableEntity,
	wiki.ErrSecretUnclosed:            http.StatusUnprocessableEntity,
	wiki.ErrSummaryRequired:           http.StatusUnprocessableEntity,
	wiki.ErrInvalidTags:               http.StatusUnprocessableEntity,
	wiki.ErrInvalidMove:               http.StatusUnprocessableEntity,
	wiki.ErrInvalidLevel:              http.StatusUnprocessableEntity,
	wiki.ErrLevelBelowParent:          http.StatusUnprocessableEntity,
	wiki.ErrInvalidAnnouncement:       http.StatusUnprocessableEntity,
	wiki.ErrInvalidTemplate:           http.StatusUnprocessableEntity,
	wiki.ErrInvalidReview:             http.StatusUnprocessableEntity,
	wiki.ErrApprovalRequired:          http.StatusConflict,
	wiki.ErrInvalidOverride:           http.StatusUnprocessableEntity,
	wiki.ErrMergeConflict:             http.StatusConflict,
	proposals.ErrNoChanges:            http.StatusUnprocessableEntity,
	reading.ErrInvalidAudience:        http.StatusUnprocessableEntity,
	reading.ErrInvalidRequest:         http.StatusUnprocessableEntity,
	reading.ErrPageChanged:            http.StatusConflict,
	reading.ErrQuizRequired:           http.StatusConflict,
	quiz.ErrInvalidQuiz:               http.StatusUnprocessableEntity,
	quiz.ErrNoAttempts:                http.StatusConflict,
	quiz.ErrCooldown:                  http.StatusConflict,
	quiz.ErrAttemptClosed:             http.StatusConflict,
	quiz.ErrQuizPublished:             http.StatusConflict,
	proposals.ErrCommentRequired:      http.StatusUnprocessableEntity,
	proposals.ErrClosed:               http.StatusConflict,
	proposals.ErrSelfApproval:         http.StatusConflict,
	proposals.ErrInvalid:              http.StatusBadRequest,
	shares.ErrInvalid:                 http.StatusUnprocessableEntity,
	shares.ErrCommentRequired:         http.StatusUnprocessableEntity,
	shares.ErrClosed:                  http.StatusConflict,
	repo.ErrNotShareable:              http.StatusUnprocessableEntity,
	sealed.ErrInvalid:                 http.StatusUnprocessableEntity,
	sealed.ErrPasswordShort:           http.StatusUnprocessableEntity,
	sealed.ErrWrongPassword:           http.StatusUnprocessableEntity,
	sealed.ErrConfirm:                 http.StatusUnprocessableEntity,
	sealed.ErrLocked:                  http.StatusLocked,
	sealed.ErrReadOnly:                http.StatusConflict, // ya sabe que existe: no es el 404 de §3.3
	sealed.ErrSecondFactor:            http.StatusConflict,
	sealed.ErrVaultShort:              http.StatusUnprocessableEntity,
	sealed.ErrWrongVaultKey:           http.StatusUnprocessableEntity,
	sealed.ErrNoUser:                  http.StatusUnprocessableEntity,
	sealed.ErrNoVault:                 http.StatusConflict,
	sealed.ErrNoReset:                 http.StatusConflict,
	notify.ErrInvalidPrefs:            http.StatusUnprocessableEntity,
	media.ErrTooLarge:                 http.StatusRequestEntityTooLarge,
	media.ErrUnsupportedType:          http.StatusUnsupportedMediaType,
	branding.ErrInvalid:               http.StatusUnprocessableEntity,
	branding.ErrLocked:                http.StatusConflict,
	branding.ErrTooLarge:              http.StatusRequestEntityTooLarge,
	branding.ErrUnsupportedType:       http.StatusUnsupportedMediaType,
	mail.ErrInvalid:                   http.StatusUnprocessableEntity,
	mail.ErrLocked:                    http.StatusConflict,
	mail.ErrNotConfigured:             http.StatusConflict,
	offboarding.ErrSelf:               http.StatusConflict,
	offboarding.ErrAlreadyOffboarded:  http.StatusConflict,
	offboarding.ErrOffboardingPending: http.StatusConflict,
	offboarding.ErrAlreadyActive:      http.StatusConflict,
	offboarding.ErrUserInactive:       http.StatusConflict,
	offboarding.ErrInvalidReceiver:    http.StatusUnprocessableEntity,
	offboarding.ErrNeedsAdmin:         http.StatusConflict,
	ldap.ErrMappingExists:             http.StatusConflict,
	ldap.ErrAlreadyLinked:             http.StatusConflict,
	ldap.ErrLastLocalSuperadmin:       http.StatusConflict,
	ldap.ErrNoMappedGroup:             http.StatusUnprocessableEntity,
	ldap.ErrUserNotFound:              http.StatusUnprocessableEntity,
	ldap.ErrUserInactive:              http.StatusConflict,
	ldap.ErrSyncDisabled:              http.StatusConflict,
	ldap.ErrSyncRunning:               http.StatusConflict,
	backups.ErrInvalid:                http.StatusUnprocessableEntity,
	backups.ErrLocked:                 http.StatusConflict,
	backups.ErrNoKey:                  http.StatusUnprocessableEntity,
	backups.ErrBusy:                   http.StatusConflict,
	backups.ErrConfirm:                http.StatusUnprocessableEntity,
	backups.ErrNotBackup:              http.StatusUnprocessableEntity,
	backups.ErrOtherKey:               http.StatusUnprocessableEntity,
	backups.ErrNewer:                  http.StatusUnprocessableEntity,
	backups.ErrWrongKey:               http.StatusUnprocessableEntity,
	// El tope de Argon2id siguió lleno (QA-03, QA-04): reintentar en un momento.
	crypto.ErrBusy: http.StatusTooManyRequests,
}

// fail traduce un error de dominio a su respuesta; cualquier otro es un 500.
// repo.ErrNotFound es siempre el 404 uniforme (SPEC §3.3).
func (a api) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, repo.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	if errors.Is(err, crypto.ErrBusy) {
		// Sin Retry-After el cliente reintenta enseguida y vuelve a llenar la cola (revisión KW-08).
		w.Header().Set("Retry-After", "5")
	}
	for e, status := range domainErrors {
		if errors.Is(err, e) {
			a.error(w, r, status, e.Error(), nil)
			return
		}
	}
	a.error(w, r, http.StatusInternalServerError, "internal", err)
}

// clientIP usa la dirección de la conexión; con trust_proxy, middleware.Proxy ya la reemplazó
// por la de quien pide (§21.2.1).
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// metrics es /metrics en el formato de Prometheus (§13.5). Fuera de metrics.allow_cidrs, el 404
// de cualquier ruta que no existe.
func (a api) metrics(w http.ResponseWriter, r *http.Request) {
	if a.Metrics == nil || !a.Metrics.Allowed(clientIP(r)) {
		a.error(w, r, http.StatusNotFound, "not_found", nil)
		return
	}
	ctx := r.Context()
	var samples []metrics.Sample
	add := func(name, help, typ, labels string, v float64) {
		samples = append(samples, metrics.Sample{Name: name, Help: help, Type: typ, Labels: labels, Value: v})
	}
	add("kudawiki_up", "1 while the server answers.", "gauge", "", 1)
	add("kudawiki_password_reset_unknown_total", "Password resets requested for addresses with no account since start.", "counter", "",
		float64(a.Auth.UnknownResets()))
	if g, err := a.Read.Gauges(ctx, time.Now()); err == nil {
		add("kudawiki_email_outbox_pending", "Emails waiting to be delivered.", "gauge", "", float64(g.EmailPending))
		add("kudawiki_sessions", "Sessions seen in the last 12 hours.", "gauge", "", float64(g.Sessions))
		add("kudawiki_users_active", "Active accounts.", "gauge", "", float64(g.ActiveUsers))
		add("kudawiki_database_bytes", "Size of wiki.db.", "gauge", "", float64(g.DatabaseBytes))
	}
	if b, _, err := health.BackupChecks(ctx, a.Read, time.Now()); err == nil {
		for _, s := range []struct {
			kind string
			run  *jobs.JobRun
		}{{"daily", b.Daily}, {"upload", b.Upload}, {"verify", b.Verify}} {
			if s.run == nil {
				continue
			}
			ok := 1.0
			if s.run.Error != "" {
				ok = 0
			}
			add("kudawiki_backup_last_run_timestamp_seconds", "When each backup step last ran.", "gauge", `kind="`+s.kind+`"`, float64(s.run.At.Unix()))
			add("kudawiki_backup_last_run_success", "1 if the last run of each backup step worked.", "gauge", `kind="`+s.kind+`"`, ok)
		}
	}
	if st, ok := a.Clock.State(ctx); ok && st.Error == "" {
		add("kudawiki_clock_offset_seconds", "Offset from the NTP server (time.ntp_server).", "gauge", "", float64(st.OffsetMS)/1000)
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	a.Metrics.Write(w, samples)
}
