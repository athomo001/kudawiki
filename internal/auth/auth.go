// Package auth implementa el login local y las sesiones (SPEC §8.1, §8.2).
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/athomo001/kudawiki/internal/audit"
	"github.com/athomo001/kudawiki/internal/ratelimit"
	"github.com/athomo001/kudawiki/internal/repo"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/oklog/ulid/v2"
)

const (
	sessionIdle     = 12 * time.Hour     // SPEC §8.2
	sessionAbsolute = 7 * 24 * time.Hour // SPEC §8.2
	// SessionIdle y SessionAbsolute: la purga diaria borra con ellos las sesiones vencidas (§13.10).
	SessionIdle     = sessionIdle
	SessionAbsolute = sessionAbsolute
	touchEvery      = time.Minute // no escribir en cada request: hay un solo escritor (§13.4)

	// El segundo paso, la reautenticación y el cambio de contraseña: 10 intentos / 15 min por
	// persona (§8.1, §8.2). El login con contraseña tiene su bloqueo escalonado (lockout.go).
	loginMaxAttempts = 10
	loginWindow      = 15 * time.Minute

	// Logins por IP, con cualquier correo, antes de calcular el hash (revisión KW-03): el bloqueo
	// de §8.2 es por IP + correo, y probar correos distintos llenaba los lugares de Argon2id.
	loginPerIP = 20
)

var (
	ErrInvalidCredentials = errors.New("invalid_credentials")
	ErrNoSession          = errors.New("no_session")
)

// RateLimitedError lleva cuánto esperar, para el encabezado Retry-After.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e RateLimitedError) Error() string { return "rate_limited" }

// store es lo que auth usa de repo, declarado aquí (SPEC §16.2).
type store interface {
	CreateUser(ctx context.Context, u repo.User) error
	UserByEmail(ctx context.Context, email string) (repo.User, error)
	UserByID(ctx context.Context, id string) (repo.User, error)
	CreateSession(ctx context.Context, s repo.Session) error
	SessionByHash(ctx context.Context, tokenHash string) (repo.Session, error)
	TouchSession(ctx context.Context, tokenHash string, at time.Time) error
	SetReauth(ctx context.Context, tokenHash string, until time.Time) error
	// Mis sesiones y el aviso de inicio de sesión nuevo (§8.2).
	SessionsOf(ctx context.Context, userID string) ([]repo.Session, error)
	DeleteUserSession(ctx context.Context, userID, id string) error
	RecordLogin(ctx context.Context, userID, ip, browser string, at time.Time) (bool, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	CreateInvitedUser(ctx context.Context, u repo.User, t repo.AuthToken) error
	AcceptInvite(ctx context.Context, tokenHash string, now time.Time, passwordHash string) (string, error)
	ReplaceToken(ctx context.Context, userID, kind string, t repo.AuthToken) error
	ResetTokenUser(ctx context.Context, tokenHash string, now time.Time) (string, error)
	CompleteReset(ctx context.Context, tokenHash string, now time.Time, passwordHash string) (string, error)
	ListUsers(ctx context.Context) ([]repo.User, error)
	SetPreferences(ctx context.Context, userID, locale string, prefs repo.ReadingPrefs, editorMode string) error
	AcceptTerms(ctx context.Context, userID, rev string) error
	// El mínimo de las contraseñas locales, que fija el superadmin (§8.1).
	SiteSettings(ctx context.Context, prefix string) (map[string]string, error)
	SetSiteSettings(ctx context.Context, values map[string]*string, by string) error
	// Recuperación por consola (SPEC §13.6).
	DeleteSessions(ctx context.Context, userID string) (int64, error)
	SetPassword(ctx context.Context, userID, passwordHash string) error
	UnlockLogin(ctx context.Context, userID string, at time.Time) error
	LoginUnlockedAt(ctx context.Context, email string) (time.Time, error)
	// Perfil (SPEC §8.5.2, §14.1).
	SetFullName(ctx context.Context, userID, fullName string) error
	ChangePassword(ctx context.Context, userID, passwordHash string) error
	DeleteOtherSessions(ctx context.Context, userID, keepTokenHash string) (int64, error)
	SetAvatar(ctx context.Context, userID string, png []byte) error
	Avatar(ctx context.Context, userID string) ([]byte, error)
	// Segundo factor (SPEC §8.1).
	TOTPOf(ctx context.Context, userID string) (repo.TOTP, error)
	SetPendingTOTP(ctx context.Context, userID string, secretEnc []byte, keyVersion int) error
	EnableTOTP(ctx context.Context, userID string, step int64, codeHashes []string) error
	UseTOTPStep(ctx context.Context, userID string, step int64) (bool, error)
	UseRecoveryCode(ctx context.Context, userID, codeHash string) (bool, error)
	RecoveryCodesLeft(ctx context.Context, userID string) (int, error)
	DisableTOTP(ctx context.Context, userID string) error
	IsAreaAdmin(ctx context.Context, userID string) (bool, error)
	// Passkeys (SPEC §8.1).
	CreatePasskey(ctx context.Context, p repo.Passkey) error
	PasskeysOf(ctx context.Context, userID string) ([]repo.Passkey, error)
	UsePasskey(ctx context.Context, id string, signCount uint32, backupState bool, at time.Time) error
	DeletePasskey(ctx context.Context, userID, id string) error
	DeletePasskeys(ctx context.Context, userID string) (int64, error)
}

type Service struct {
	store     store
	audit     *audit.Recorder
	now       func() time.Time
	dummyHash string // se verifica contra él cuando el email no existe, para no revelarlo por el tiempo
	email     Email  // el correo de §8.5; vacío en la consola
	resetTTL  time.Duration
	inviteTTL time.Duration
	async     func(func()) // lo que corre fuera de la petición; los tests lo hacen sincrónico
	mfa       SecondFactor
	rp        *webauthn.WebAuthn // nil si base_url no admite passkeys (§8.1)
	directory Directory          // nil sin LDAP (§8.6)

	// unknownResets cuenta los pedidos de restablecimiento a correos que no existen: no van a la
	// auditoría (cualquiera podría llenarla, §11.2), pero un pico se ve en /metrics (§8.5, B12).
	unknownResets atomic.Int64

	tries *ratelimit.Window // intentos por clave: segundo paso, reauth, restablecimiento, login por IP

	mu         sync.Mutex
	lockouts   map[string]lockout      // el login con contraseña, por IP + correo (§8.2)
	challenges map[string]mfaChallenge // por hash del token: el segundo paso del login (§8.1)
	ceremonies map[string]ceremony     // registros y verificaciones de passkeys empezados
}

type mfaChallenge struct {
	userID  string
	expires time.Time
}

// LoginResult es la sesión o, si la persona tiene 2FA, el desafío del segundo paso y con qué puede
// darlo ("totp", "passkey"). Session y Challenge son tokens en claro que solo viajan en una cookie.
type LoginResult struct {
	Session   string
	Challenge string
	Methods   []string
}

// background corre fuera de la petición los correos de aviso. Un panic queda en el log en vez de
// tumbar la wiki (revisión KW-04).
func background(f func()) {
	go func() {
		defer func() {
			if p := recover(); p != nil {
				slog.Error("job panic", "job", "auth_async", "panic", p, "stack", string(debug.Stack()))
			}
		}()
		f()
	}()
}

func NewService(s store, rec *audit.Recorder, now func() time.Time) (*Service, error) {
	dummy, err := HashPassword(context.Background(), "kudawiki-timing-equalizer")
	if err != nil {
		return nil, err
	}
	return &Service{store: s, audit: rec, now: now, dummyHash: dummy, tries: ratelimit.NewWindow(now), lockouts: map[string]lockout{},
		challenges: map[string]mfaChallenge{}, ceremonies: map[string]ceremony{},
		resetTTL: defaultResetTTL, inviteTTL: defaultInviteTTL, async: background}, nil
}

// CreateSuperadmin es el único alta de usuarios de F1: la usa `kudawiki init` (SPEC §13.6).
func (s *Service) CreateSuperadmin(ctx context.Context, email, fullName, password string) error {
	email, fullName = strings.TrimSpace(email), strings.TrimSpace(fullName)
	if !validUser(email, fullName) {
		return ErrInvalidUser
	}
	if err := s.checkPolicy(ctx, password); err != nil {
		return err
	}
	hash, err := HashPassword(ctx, password)
	if err != nil {
		return err
	}
	return s.store.CreateUser(ctx, repo.User{
		ID: ulid.Make().String(), Email: email, FullName: fullName,
		PasswordHash: hash, IsGlobalAdmin: true, IsActive: true, Locale: "es",
	})
}

// Login devuelve la sesión, o el desafío del segundo paso si la persona tiene 2FA. Email
// inexistente, cuenta desactivada o contraseña incorrecta dan el mismo error y tardan lo mismo.
// Si no es una cuenta local con esa contraseña, se prueba el directorio (§8.6.2), siempre después
// del tope de intentos: cada bind fallido suma a la política de bloqueo de AD, y sin el tope
// cualquiera podría bloquear cuentas de la empresa a través de la wiki.
func (s *Service) Login(ctx context.Context, ip, email, password string) (LoginResult, error) {
	if _, err := s.count("login-ip|"+ratelimit.Network(ip), loginPerIP, time.Minute); err != nil {
		return LoginResult{}, err
	}
	key := ip + "|" + strings.ToLower(strings.TrimSpace(email))
	n, wait, err := s.tryLogin(key)
	if errors.As(err, new(RateLimitedError)) {
		// El bloqueo vive en la memoria de este proceso y `kudawiki admin unlock` corre en otro:
		// deja la hora en la BD, y solo se consulta cuando hay bloqueo (SPEC §13.6).
		at, uerr := s.store.LoginUnlockedAt(ctx, strings.TrimSpace(email))
		if uerr != nil {
			return LoginResult{}, uerr
		}
		if s.liftLogin(key, at) {
			n, wait, err = s.tryLogin(key)
		}
	}
	if err != nil {
		return LoginResult{}, err
	}

	u, err := s.store.UserByEmail(ctx, strings.TrimSpace(email))
	if err != nil && !errors.Is(err, repo.ErrNotFound) {
		return LoginResult{}, err
	}
	ok := false
	// Sin "@" y sin cuenta no puede haber una local: es el usuario de la red (ana, EMPRESA\ana) y
	// el hash de relleno no ocultaría nada; solo gastaría un lugar de Argon2id (revisión KL-04).
	if u.ID != "" || strings.Contains(email, "@") || s.directory == nil {
		hash := u.PasswordHash
		if hash == "" {
			hash = s.dummyHash
		}
		if ok, err = VerifyPassword(ctx, hash, password); err != nil {
			return LoginResult{}, err
		}
		ok = ok && u.ID != "" && u.PasswordHash != "" && u.IsActive
	}
	var meta map[string]any
	if !ok && s.directory != nil {
		du, err := s.directory.Login(ctx, strings.TrimSpace(email), password)
		switch {
		case err == nil:
			u, ok, meta = du, true, map[string]any{"method": "ldap"}
		case !errors.Is(err, ErrInvalidCredentials):
			return LoginResult{}, err
		}
	}
	if !ok {
		s.auditFailure(ctx, u, n, wait)
		if wait > 0 {
			// El intento que bloquea ya lo dice: la pantalla muestra la espera sin otro intento (§8.2).
			return LoginResult{}, RateLimitedError{RetryAfter: wait}
		}
		return LoginResult{}, ErrInvalidCredentials
	}

	s.forgetLogin(key)
	if u.TOTPEnabled || u.Passkeys > 0 {
		return s.challenge(u)
	}
	token, err := s.startSession(ctx, u, meta)
	return LoginResult{Session: token}, err
}

// startSession abre la sesión de quien ya probó quién es. meta dice cómo, para la auditoría.
func (s *Service) startSession(ctx context.Context, u repo.User, meta map[string]any) (string, error) {
	token, err := newToken()
	if err != nil {
		return "", err
	}
	now, c := s.now(), clientFrom(ctx)
	if err := s.store.CreateSession(ctx, repo.Session{TokenHash: hashToken(token), ID: ulid.Make().String(), UserID: u.ID,
		CreatedAt: now, LastSeenAt: now, IP: c.IP, UserAgent: c.UserAgent}); err != nil {
		return "", err
	}
	s.noticeNewLogin(ctx, u, c)
	s.audit.Record(ctx, audit.Event{Action: audit.AuthLogin, TargetType: "user", TargetID: u.ID, Actor: actorOf(u), Meta: meta})
	return token, nil
}

// forget olvida los intentos fallidos de una clave tras un acierto.
func (s *Service) forget(key string) { s.tries.Forget(key) }

// auditFailure no registra cada intento: el login es público y cualquiera podría llenar la
// auditoría (§11.2). Por persona existente e IP se registra el primer fallo de cada serie y cada
// bloqueo, con el conteo y la espera. Los intentos contra emails que no existen no se registran.
func (s *Service) auditFailure(ctx context.Context, u repo.User, attempt int, wait time.Duration) {
	if u.ID == "" {
		return
	}
	e := audit.Event{TargetType: "user", TargetID: u.ID, Actor: actorOf(u), Meta: map[string]any{"attempts": attempt}}
	switch {
	case wait > 0:
		e.Action = audit.AuthLockout
		e.Meta["wait_minutes"] = int(wait.Minutes())
	case attempt == 1:
		e.Action = audit.AuthLoginFailed
	default:
		return
	}
	s.audit.Record(ctx, e)
}

func actorOf(u repo.User) *audit.Actor {
	return &audit.Actor{ID: u.ID, Email: u.Email, Name: u.FullName}
}

// allow cuenta intentos de login por ventana fija; al pasar el tope, bloquea hasta que la
// ventana venza. Devuelve el número de este intento dentro de la ventana.
func (s *Service) allow(key string) (int, error) { return s.count(key, loginMaxAttempts, loginWindow) }

// count es el contador de allow con otro tope y otra ventana (el formulario de §8.5.1).
func (s *Service) count(key string, limit int, window time.Duration) (int, error) {
	n, retry := s.tries.Take(key, limit, window)
	if retry > 0 {
		return 0, RateLimitedError{RetryAfter: retry}
	}
	return n, nil
}

// Authenticate valida la sesión y devuelve su usuario. Una sesión vencida se borra al verla.
func (s *Service) Authenticate(ctx context.Context, token string) (repo.User, error) {
	return s.session(ctx, token, true)
}

// Check valida la sesión como Authenticate pero no cuenta como actividad: lo que se repite
// solo, como el latido del aviso de edición (§4.11), no debe mantener viva una sesión que
// nadie usa (la inactividad de §8.2).
func (s *Service) Check(ctx context.Context, token string) (repo.User, error) {
	return s.session(ctx, token, false)
}

func (s *Service) session(ctx context.Context, token string, touch bool) (repo.User, error) {
	if token == "" {
		return repo.User{}, ErrNoSession
	}
	h := hashToken(token)
	sess, err := s.store.SessionByHash(ctx, h)
	if errors.Is(err, repo.ErrNotFound) {
		return repo.User{}, ErrNoSession
	}
	if err != nil {
		return repo.User{}, err
	}
	now := s.now()
	if expired(sess, now) {
		return repo.User{}, errors.Join(ErrNoSession, s.store.DeleteSession(ctx, h))
	}
	u, err := s.store.UserByID(ctx, sess.UserID)
	if err != nil {
		return repo.User{}, err
	}
	if !u.IsActive {
		return repo.User{}, ErrNoSession
	}
	if touch && now.Sub(sess.LastSeenAt) > touchEvery {
		if err := s.store.TouchSession(ctx, h, now); err != nil {
			return repo.User{}, err
		}
	}
	return u, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if err := s.store.DeleteSession(ctx, hashToken(token)); err != nil {
		return err
	}
	s.audit.Record(ctx, audit.Event{Action: audit.AuthLogout})
	return nil
}

// newToken: 32 bytes aleatorios, para sesiones e invitaciones (SPEC §8.2, §8.5).
func newToken() (string, error) {
	raw := make([]byte, 32)
	rand.Read(raw) // desde Go 1.24 nunca falla: sin aleatoriedad, el programa se detiene
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// hashToken: en la BD solo queda el SHA-256 del token (SPEC §8.2).
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
