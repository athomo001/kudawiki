// Package repo es la única capa con SQL (SPEC §3.3). Usuarios y sesiones son globales, no
// contenido de un área, por eso estas funciones no llevan Scope; todo lo de contenido sí lo llevará (F2).
package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/athomo001/kudawiki/internal/database"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var (
	// ErrNotFound es el único error de "no existe"; quien llama decide cómo responder.
	ErrNotFound = errors.New("not found")
	// ErrConflict: violación de unicidad (email o slug ya usados).
	ErrConflict = errors.New("conflict")
)

// conflict traduce la violación de UNIQUE del driver a ErrConflict. La ruta reservada por un
// sellado (los triggers slug_reserved de la migración 0036) da el mismo error que una ruta
// ocupada: quien choca no se entera de que ahí hay un sellado (§6.1).
func conflict(err error) error {
	var se *sqlite.Error
	if errors.As(err, &se) && (se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE ||
		se.Code() == sqlite3.SQLITE_CONSTRAINT_TRIGGER && strings.Contains(se.Error(), "slug_reserved")) {
		return ErrConflict
	}
	return err
}

type Repo struct{ db *database.DB }

func New(db *database.DB) *Repo { return &Repo{db: db} }

type User struct {
	ID           string
	Email        string
	FullName     string
	PasswordHash string // vacío si no tiene contraseña local
	// AuthSource es local o ldap (§8.6.3); LDAPGUID, la identidad en el directorio de una cuenta
	// ldap, y LDAPDN, dónde estaba la última vez que se la vio.
	AuthSource    string
	LDAPGUID      string
	LDAPDN        string
	IsGlobalAdmin bool
	IsActive      bool
	Locale        string
	ReadingPrefs  ReadingPrefs
	EditorMode    string // markdown o visual (§4.2)
	Invited       bool   // creado por invitación y todavía sin contraseña (SPEC §8.5.3)
	HasAvatar     bool   // la foto se lee aparte (Avatar): no viaja en cada request
	TOTPEnabled   bool   // el secreto se lee aparte (TOTPOf), solo al verificar un código (§8.1)
	Passkeys      int    // cuántas tiene; las credenciales se leen aparte (PasskeysOf, §8.1)
	HasVault      bool   // configuró su clave de bóveda (§6.3); las llaves se leen aparte (VaultOf)
	TermsRev      string // versión de las condiciones de uso que aceptó (§8.8); "" si ninguna
	// Baja (§8.4): OffboardingAt es el fin de la gracia de una baja en curso y OffboardedAt cuándo
	// se completó. Cero si no hay.
	OffboardingAt time.Time
	OffboardedAt  time.Time
}

// ReadingPrefs son las preferencias de lectura de SPEC §15. Los valores los valida auth.
type ReadingPrefs struct {
	Font string `json:"font"` // default | dyslexic | legible
	Wide bool   `json:"wide"`
}

type Session struct {
	TokenHash  string
	ID         string // el nombre público, para "Mis sesiones" (§8.2)
	UserID     string
	IP         string
	UserAgent  string
	CreatedAt  time.Time
	LastSeenAt time.Time
	// ReauthUntil es hasta cuándo vale la reautenticación de esta sesión (§8.2); cero si no hubo.
	ReauthUntil time.Time
}

func (r *Repo) CreateUser(ctx context.Context, u User) error {
	_, err := r.db.Write.ExecContext(ctx,
		`INSERT INTO users (id, email, full_name, password_hash, is_global_admin, is_active, locale, invited_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, CASE WHEN ? THEN CURRENT_TIMESTAMP END)`,
		u.ID, u.Email, u.FullName, sql.NullString{String: u.PasswordHash, Valid: u.PasswordHash != ""},
		u.IsGlobalAdmin, u.IsActive, u.Locale, u.Invited)
	return conflict(err)
}

const userColumns = `id, email, full_name, COALESCE(password_hash, ''), is_global_admin, is_active, locale, reading_prefs_json,
	invited_at IS NOT NULL, avatar_png IS NOT NULL, totp_enabled,
	(SELECT COUNT(*) FROM passkeys WHERE passkeys.user_id = users.id), offboarding_at, offboarded_at, auth_source, COALESCE(ldap_guid, ''), COALESCE(ldap_dn, ''), vault_pubkey IS NOT NULL, editor_mode, terms_rev`

func (r *Repo) UserByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(r.db.Read.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE email = ?`, email))
}

func (r *Repo) UserByID(ctx context.Context, id string) (User, error) {
	return scanUser(r.db.Read.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id))
}

// ListUsers es para el panel del superadmin: los usuarios no son contenido de un área.
func (r *Repo) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := r.db.Read.QueryContext(ctx, `SELECT `+userColumns+` FROM users ORDER BY full_name`)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanUser)
}

type scanner interface{ Scan(dest ...any) error }

func scanUser(row scanner) (User, error) {
	var u User
	var prefs string
	var offboarding, offboarded sql.NullTime
	err := row.Scan(&u.ID, &u.Email, &u.FullName, &u.PasswordHash, &u.IsGlobalAdmin, &u.IsActive, &u.Locale, &prefs, &u.Invited, &u.HasAvatar, &u.TOTPEnabled, &u.Passkeys,
		&offboarding, &offboarded, &u.AuthSource, &u.LDAPGUID, &u.LDAPDN, &u.HasVault, &u.EditorMode, &u.TermsRev)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	u.OffboardingAt, u.OffboardedAt = offboarding.Time, offboarded.Time
	// '{}' (la fila nunca tocó sus preferencias) deja Font vacío: es la predeterminada.
	if err := json.Unmarshal([]byte(prefs), &u.ReadingPrefs); err != nil {
		return User{}, err
	}
	if u.ReadingPrefs.Font == "" {
		u.ReadingPrefs.Font = "default"
	}
	return u, nil
}

// AcceptTerms guarda que la persona aceptó la versión rev de las condiciones de uso (§8.8).
func (r *Repo) AcceptTerms(ctx context.Context, userID, rev string) error {
	_, err := r.db.Write.ExecContext(ctx,
		`UPDATE users SET terms_rev = ?, terms_accepted_at = CURRENT_TIMESTAMP WHERE id = ?`, rev, userID)
	return err
}

// SetPreferences cambia el idioma, las preferencias de lectura (SPEC §15) y el modo del editor
// (§4.2) de una persona.
func (r *Repo) SetPreferences(ctx context.Context, userID, locale string, prefs ReadingPrefs, editorMode string) error {
	b, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	res, err := r.db.Write.ExecContext(ctx,
		`UPDATE users SET locale = ?, reading_prefs_json = ?, editor_mode = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
		locale, string(b), editorMode, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// collect recorre las filas con la misma función de lectura que usan las consultas de una fila.
func collect[T any](rows *sql.Rows, scan func(scanner) (T, error)) ([]T, error) {
	defer rows.Close()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *Repo) CreateSession(ctx context.Context, s Session) error {
	_, err := r.db.Write.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, id, user_id, created_at, last_seen_at, ip, user_agent) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		s.TokenHash, s.ID, s.UserID, s.CreatedAt.UTC(), s.LastSeenAt.UTC(), s.IP, s.UserAgent)
	return err
}

func (r *Repo) SessionByHash(ctx context.Context, tokenHash string) (Session, error) {
	s := Session{TokenHash: tokenHash}
	var reauth sql.NullTime
	err := r.db.Read.QueryRowContext(ctx,
		`SELECT user_id, created_at, last_seen_at, reauth_until FROM sessions WHERE token_hash = ?`, tokenHash).
		Scan(&s.UserID, &s.CreatedAt, &s.LastSeenAt, &reauth)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	s.ReauthUntil = reauth.Time
	return s, err
}

// SetReauth deja reautenticada una sesión hasta until (§8.2).
func (r *Repo) SetReauth(ctx context.Context, tokenHash string, until time.Time) error {
	_, err := r.db.Write.ExecContext(ctx, `UPDATE sessions SET reauth_until = ? WHERE token_hash = ?`, until.UTC(), tokenHash)
	return err
}

func (r *Repo) TouchSession(ctx context.Context, tokenHash string, at time.Time) error {
	_, err := r.db.Write.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE token_hash = ?`, at.UTC(), tokenHash)
	return err
}

func (r *Repo) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := r.db.Write.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

// DeleteSessions cierra las sesiones de una persona, o las de todos si userID está vacío
// (SPEC §13.6). Devuelve cuántas cerró.
func (r *Repo) DeleteSessions(ctx context.Context, userID string) (int64, error) {
	res, err := r.db.Write.ExecContext(ctx, `DELETE FROM sessions WHERE ? = '' OR user_id = ?`, userID, userID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SetPassword fija la contraseña de una persona desde la consola (SPEC §13.6). Como al
// restablecerla (§8.5.1), en la misma transacción se cierran sus sesiones y se anulan sus
// enlaces sin usar: una invitación pendiente ya no sirve para elegir otra.
func (r *Repo) SetPassword(ctx context.Context, userID, passwordHash string) error {
	tx, err := r.db.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE users SET password_hash = ?, invited_at = NULL, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, passwordHash, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	for _, q := range []string{`DELETE FROM auth_tokens WHERE user_id = ? AND used_at IS NULL`, `DELETE FROM sessions WHERE user_id = ?`} {
		if _, err := tx.ExecContext(ctx, q, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ChangePassword cambia la contraseña desde el perfil (SPEC §8.5.2). A diferencia de
// SetPassword no cierra sesiones: cerrar las demás lo decide la persona (DeleteOtherSessions).
func (r *Repo) ChangePassword(ctx context.Context, userID, passwordHash string) error {
	return r.updateUser(ctx, `UPDATE users SET password_hash = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, passwordHash, userID)
}

// DeleteOtherSessions cierra las sesiones de una persona menos la que está usando (§8.2).
func (r *Repo) DeleteOtherSessions(ctx context.Context, userID, keepTokenHash string) (int64, error) {
	res, err := r.db.Write.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, keepTokenHash)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SetFullName cambia el nombre con que la persona aparece en la wiki (SPEC §14.1).
func (r *Repo) SetFullName(ctx context.Context, userID, fullName string) error {
	return r.updateUser(ctx, `UPDATE users SET full_name = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, fullName, userID)
}

// SetAvatar guarda la foto ya procesada (PNG de 128 px) o la quita con nil (SPEC §8.6.3).
func (r *Repo) SetAvatar(ctx context.Context, userID string, png []byte) error {
	return r.updateUser(ctx, `UPDATE users SET avatar_png = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, png, userID)
}

// Avatar devuelve la foto de una persona; ErrNotFound si no tiene.
func (r *Repo) Avatar(ctx context.Context, userID string) ([]byte, error) {
	var png []byte
	err := r.db.Read.QueryRowContext(ctx, `SELECT avatar_png FROM users WHERE id = ? AND avatar_png IS NOT NULL`, userID).Scan(&png)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return png, err
}

// updateUser corre un UPDATE de una fila de users; ErrNotFound si la persona no existe.
func (r *Repo) updateUser(ctx context.Context, query string, args ...any) error {
	res, err := r.db.Write.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// UnlockLogin deja la hora del desbloqueo (SPEC §13.6); el servidor la lee al ver el bloqueo.
func (r *Repo) UnlockLogin(ctx context.Context, userID string, at time.Time) error {
	_, err := r.db.Write.ExecContext(ctx, `UPDATE users SET login_unlocked_at = ? WHERE id = ?`, at.UTC(), userID)
	return err
}

// LoginUnlockedAt es la hora del último desbloqueo por consola; cero si nunca hubo uno o si el
// email no existe.
func (r *Repo) LoginUnlockedAt(ctx context.Context, email string) (time.Time, error) {
	var at sql.NullTime
	err := r.db.Read.QueryRowContext(ctx, `SELECT login_unlocked_at FROM users WHERE email = ?`, email).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	return at.Time, err
}
