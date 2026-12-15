// Package sealed son los documentos sellados (SPEC §6, ADR-0004, ADR-0011): cifrados con una DEK
// por documento, que se guarda solo envuelta (contraseña, bóveda, MASTER_KEY) y que, ya abierta,
// vive solo en la memoria del servidor, atada a una sesión y a un documento.
package sealed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/athomo001/kudawiki/internal/audit"
	"github.com/athomo001/kudawiki/internal/crypto"
	"github.com/athomo001/kudawiki/internal/ratelimit"
	"github.com/athomo001/kudawiki/internal/repo"
	"github.com/athomo001/kudawiki/internal/wiki"
	"github.com/oklog/ulid/v2"
)

var (
	// ErrInvalid: datos que no sirven (ruta, título, tamaño) o una forma de abrir que no le toca.
	ErrInvalid = errors.New("invalid_sealed")
	// ErrPasswordShort: la contraseña del documento tiene menos de 6 caracteres (§6.1).
	ErrPasswordShort = errors.New("sealed_password_short")
	ErrWrongPassword = errors.New("sealed_wrong_password")
	// ErrLocked: el documento no está abierto en esta sesión (o pasaron 15 minutos sin usarlo).
	ErrLocked = errors.New("sealed_locked")
	// ErrReadOnly: quien lo abrió no lo puede cambiar ni borrar.
	ErrReadOnly = errors.New("sealed_read_only")
	// ErrConfirm: el borrado definitivo pide escribir BORRAR (§6.1).
	ErrConfirm = errors.New("confirm_required")
	// ErrVaultShort: la clave de bóveda tiene menos de 6 caracteres, como la de un documento.
	ErrVaultShort = errors.New("vault_key_short")
	// ErrNoVault: quien abre o recibe el acceso todavía no configuró su clave de bóveda (§6.3).
	ErrNoVault = errors.New("vault_missing")
	// ErrWrongVaultKey: la clave de bóveda no abre su bóveda.
	ErrWrongVaultKey = errors.New("vault_wrong_key")
	// ErrNoUser: el correo no es de una cuenta activa a la que se le pueda dar acceso.
	ErrNoUser = errors.New("sealed_user_not_found")
)

// RateLimitedError: pasó el tope de contraseñas equivocadas; lleva cuánto esperar.
type RateLimitedError struct{ RetryAfter time.Duration }

func (RateLimitedError) Error() string { return "rate_limited" }

const (
	minPassword = 6 // decisión del dueño (§6.1)
	maxPassword = 1024
	// unlockTTL: el documento abierto se cierra solo tras 15 minutos sin usarlo (§6.2).
	unlockTTL = 15 * time.Minute
	// 5 contraseñas por documento y persona cada 15 minutos (§6.4).
	maxAttempts   = 5
	attemptWindow = 15 * time.Minute
	confirmWord   = "BORRAR"
)

type store interface {
	CreateSealed(ctx context.Context, s repo.Scope, d repo.NewSealed) error
	SealedByID(ctx context.Context, userID, id string) (repo.SealedDoc, error)
	SealedInArea(ctx context.Context, s repo.Scope, userID string) ([]repo.SealedRef, error)
	SealedKeyOf(ctx context.Context, pageID, holderType, userID string) (repo.SealedKey, error)
	SealedRevisionOf(ctx context.Context, pageID string, n int) (repo.SealedRevision, error)
	SealedHistory(ctx context.Context, pageID string) ([]repo.SealedRevision, error)
	SaveSealed(ctx context.Context, pageID, actorID string, base int, payload []byte) error
	DeleteSealed(ctx context.Context, pageID string) error
	UserByEmail(ctx context.Context, email string) (repo.User, error)
	VaultOf(ctx context.Context, userID string) (repo.Vault, error)
	SetVault(ctx context.Context, userID string, v repo.Vault) (int64, error)
	SealedGrants(ctx context.Context, pageID string) ([]repo.SealedGrant, error)
	PutSealedGrant(ctx context.Context, pageID, grantedBy string, k repo.SealedKey) error
	RevokeSealedGrant(ctx context.Context, pageID, userID string) error
	SealedHolders(ctx context.Context, pageID string) ([]string, error)
	MySealedDocs(ctx context.Context, userID string) ([]repo.MySealed, error)
	AddNotifications(ctx context.Context, wsID string, ns []repo.NewNotification) error
	AddSealedMedia(ctx context.Context, m repo.SealedMedia, uploadedBy string) error
	SealedMediaOf(ctx context.Context, pageID, id string) (repo.SealedMedia, error)
	SealedMediaList(ctx context.Context, pageID string) ([]repo.SealedMedia, error)
}

// files es el disco de la media (media.Service): los archivos de un sellado van cifrados en
// sealed/<autor>/<id>.enc, aparte de los del área y de los de otras personas.
type files interface {
	ReadUpload(filename string, body io.Reader) (name, mime string, data []byte, err error)
	PutEncrypted(wsID, authorID, id string, data []byte) error
	ReadEncrypted(wsID, id string) ([]byte, error)
	Remove(wsID, id string) error
}

// File es un archivo de un sellado, ya descifrado su nombre y su tipo.
type File struct {
	ID, Name, Mime string
	CreatedAt      time.Time
}

// Content es lo que va cifrado en cada revisión.
type Content struct {
	Title    string `json:"title"`
	Markdown string `json:"markdown"`
}

// View es un sellado abierto: lo que se guarda en claro, una revisión descifrada y si quien lo
// abrió lo puede cambiar.
type View struct {
	Doc      repo.SealedDoc
	Content  Content
	Revision repo.SealedRevision
	CanEdit  bool
}

type Service struct {
	store  store
	files  files
	audit  *audit.Recorder
	master crypto.MasterKey
	log    *slog.Logger
	now    func() time.Time

	mu    sync.Mutex
	open  map[openKey]*unlocked
	tries *ratelimit.Window // contraseñas probadas por documento y persona
}

// openKey ata la DEK abierta a una sesión (el hash de su cookie) y a un documento: abrirlo en
// otra pestaña de la misma sesión sirve, en otro navegador no.
type openKey struct{ session, page string }

type unlocked struct {
	dek  []byte
	edit bool
	user string // para cerrarlo a esa persona al quitarle el acceso
	used time.Time
}

func NewService(s store, f files, rec *audit.Recorder, master crypto.MasterKey, log *slog.Logger, now func() time.Time) *Service {
	return &Service{store: s, files: f, audit: rec, master: master, log: log, now: now, open: map[openKey]*unlocked{}, tries: ratelimit.NewWindow(now)}
}

// Session es la clave de la sesión en el mapa de documentos abiertos: el hash de su token, para
// que la memoria del servidor no guarde tokens de sesión en claro.
func Session(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Create sella un documento nuevo en el área de sc y lo deja abierto en la sesión de quien lo
// crea. El autor elige cómo se abre (§6.2): con una contraseña, y entonces la DEK se envuelve solo
// con ella y nadie la recupera si se olvida; o con su sesión (bySession), y la envuelve la
// MASTER_KEY, que el servidor usa solo para él.
func (s *Service) Create(ctx context.Context, sc repo.Scope, actorID, session, slug, password string, bySession bool, c Content) (string, error) {
	c.Title = strings.TrimSpace(c.Title)
	if err := wiki.CheckPage(slug, c.Title, c.Markdown, ""); err != nil {
		return "", ErrInvalid
	}
	if n := utf8.RuneCountInString(password); bySession && n > 0 || n > maxPassword {
		return "", ErrInvalid
	} else if !bySession && n < minPassword {
		return "", ErrPasswordShort
	}
	id := ulid.Make().String()
	dek, err := crypto.NewDEK()
	if err != nil {
		return "", err
	}
	payload, err := seal(dek, id, 1, c)
	if err != nil {
		return "", err
	}
	key, err := s.authorKey(ctx, id, password, dek)
	if err != nil {
		return "", err
	}
	if err := s.store.CreateSealed(ctx, sc, repo.NewSealed{ID: id, Slug: slug, AuthorID: actorID, Payload: payload, Keys: []repo.SealedKey{key}}); errors.Is(err, repo.ErrConflict) {
		return "", wiki.ErrPathUnavailable
	} else if err != nil {
		return "", err
	}
	s.remember(session, id, actorID, dek, true)
	s.audit.Record(ctx, audit.Event{Action: audit.SealedCreate, WsID: sc.WsID, TargetType: "sealed", TargetID: id})
	return id, nil
}

// authorKey envuelve la DEK para el autor: con la contraseña o, sin ella, con la MASTER_KEY.
func (s *Service) authorKey(ctx context.Context, id, password string, dek []byte) (repo.SealedKey, error) {
	if password == "" {
		wrapped, err := crypto.Seal(s.master.Key, dek, keyAAD(id, "master"))
		return repo.SealedKey{Type: "master", Wrapped: wrapped, KeyVersion: s.master.Version, Permission: "edit"}, err
	}
	salt, err := crypto.NewSalt()
	if err != nil {
		return repo.SealedKey{}, err
	}
	kek, err := crypto.PasswordKEK(ctx, password, salt)
	if err != nil {
		return repo.SealedKey{}, err
	}
	wrapped, err := crypto.Seal(kek, dek, keyAAD(id, "password"))
	return repo.SealedKey{Type: "password", Salt: salt, Wrapped: wrapped, Permission: "edit"}, err
}

// access es la DEK de un documento que u ya ve (SealedByID): la abierta en esta sesión o, si el
// autor eligió abrirlo con la sesión, la que se abre ahora. Si no, ErrLocked.
func (s *Service) access(ctx context.Context, u repo.User, session string, d repo.SealedDoc) (unlocked, error) {
	if o, ok := s.unlocked(session, d.ID); ok {
		return o, nil
	}
	if !d.IsAuthor || d.HasPassword {
		return unlocked{}, ErrLocked
	}
	dek, err := s.masterDEK(ctx, d.ID)
	if errors.Is(err, repo.ErrNotFound) {
		return unlocked{}, ErrLocked // sin ninguna llave: no abre, pero se puede borrar (doctor lo muestra)
	} else if err != nil {
		return unlocked{}, err
	}
	s.remember(session, d.ID, u.ID, dek, true)
	s.audit.Record(ctx, audit.Event{Action: audit.SealedUnlock, WsID: d.WsID, TargetType: "sealed", TargetID: d.ID, Meta: map[string]any{"by": "session"}})
	return unlocked{dek: dek, edit: true}, nil
}

// InArea son los sellados del área de sc que u ve, para su árbol.
func (s *Service) InArea(ctx context.Context, sc repo.Scope, u repo.User) ([]repo.SealedRef, error) {
	return s.store.SealedInArea(ctx, sc, u.ID)
}

// Doc es el sellado si u lo ve, y si está abierto en esta sesión.
func (s *Service) Doc(ctx context.Context, u repo.User, session, id string) (repo.SealedDoc, bool, error) {
	d, err := s.store.SealedByID(ctx, u.ID, id)
	if err != nil {
		return d, false, err
	}
	if _, err := s.access(ctx, u, session, d); errors.Is(err, ErrLocked) {
		return d, false, nil
	} else if err != nil {
		return d, false, err
	}
	return d, true, nil
}

// UnlockPassword abre el documento con su contraseña: queda abierto para leer y cambiar.
func (s *Service) UnlockPassword(ctx context.Context, u repo.User, session, id, password string) error {
	d, err := s.store.SealedByID(ctx, u.ID, id)
	if err != nil {
		return err
	}
	key := id + ":" + u.ID
	if err := s.allow(key); err != nil {
		return err
	}
	k, err := s.store.SealedKeyOf(ctx, id, "password", "")
	if errors.Is(err, repo.ErrNotFound) {
		return ErrWrongPassword // se abre con la sesión del autor: ninguna sirve
	} else if err != nil {
		return err
	}
	kek, err := crypto.PasswordKEK(ctx, password, k.Salt)
	if err != nil {
		s.giveBack(key) // no se probó ninguna contraseña: no gasta un intento ni es un fallo
		return err
	}
	dek, err := crypto.Open(kek, k.Wrapped, keyAAD(id, "password"))
	if err != nil {
		s.audit.Record(ctx, audit.Event{Action: audit.SealedUnlockFailed, WsID: d.WsID, TargetType: "sealed", TargetID: id})
		return ErrWrongPassword
	}
	s.forget(key)
	s.remember(session, id, u.ID, dek, true)
	s.audit.Record(ctx, audit.Event{Action: audit.SealedUnlock, WsID: d.WsID, TargetType: "sealed", TargetID: id, Meta: map[string]any{"by": "password"}})
	return nil
}

// Read descifra una revisión (n = 0, la vigente) de un documento abierto en esta sesión.
func (s *Service) Read(ctx context.Context, u repo.User, session, id string, n int) (View, error) {
	d, err := s.store.SealedByID(ctx, u.ID, id)
	if err != nil {
		return View{}, err
	}
	o, err := s.access(ctx, u, session, d)
	if err != nil {
		return View{}, err
	}
	rev, err := s.store.SealedRevisionOf(ctx, id, n)
	if err != nil {
		return View{}, err
	}
	c, err := open(o.dek, id, rev.Number, rev.Payload)
	if err != nil {
		return View{}, err
	}
	return View{Doc: d, Content: c, Revision: rev, CanEdit: o.edit}, nil
}

// History son las revisiones de un documento abierto en esta sesión.
func (s *Service) History(ctx context.Context, u repo.User, session, id string) ([]repo.SealedRevision, error) {
	d, err := s.store.SealedByID(ctx, u.ID, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.access(ctx, u, session, d); err != nil {
		return nil, err
	}
	return s.store.SealedHistory(ctx, id)
}

// Save guarda una revisión nueva sobre base. No pasa por propuestas (§6.1).
func (s *Service) Save(ctx context.Context, u repo.User, session, id string, base int, c Content) (int, error) {
	d, err := s.store.SealedByID(ctx, u.ID, id)
	if err != nil {
		return 0, err
	}
	o, err := s.access(ctx, u, session, d)
	if err != nil {
		return 0, err
	}
	if !o.edit {
		return 0, ErrReadOnly
	}
	c.Title = strings.TrimSpace(c.Title)
	if err := wiki.CheckPage(d.Slug, c.Title, c.Markdown, ""); err != nil || base < 1 {
		return 0, ErrInvalid
	}
	payload, err := seal(o.dek, id, base+1, c)
	if err != nil {
		return 0, err
	}
	if err := s.store.SaveSealed(ctx, id, u.ID, base, payload); errors.Is(err, repo.ErrConflict) {
		return 0, wiki.ErrConflict // alguien guardó antes: el mismo conflicto que en una página
	} else if err != nil {
		return 0, err
	}
	return base + 1, nil
}

// Delete borra el documento para siempre, sin abrirlo (§6.1): el autor siempre puede, aunque no
// recuerde la contraseña, y nadie más puede. Avisa a quienes tenían acceso.
func (s *Service) Delete(ctx context.Context, u repo.User, id, confirm string) error {
	d, err := s.store.SealedByID(ctx, u.ID, id)
	if err != nil {
		return err
	}
	if !d.IsAuthor {
		return ErrReadOnly
	}
	if strings.TrimSpace(confirm) != confirmWord {
		return ErrConfirm
	}
	holders, err := s.store.SealedHolders(ctx, id)
	if err != nil {
		return err
	}
	media, err := s.store.SealedMediaList(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteSealed(ctx, id); err != nil {
		return err
	}
	s.close(id, "")
	s.removeFiles(media)
	// Sin título: ya no hay con qué descifrarlo, y no debe quedar en claro en la auditoría (§6.1).
	s.audit.Record(ctx, audit.Event{Action: audit.SealedPurge, WsID: d.WsID, TargetType: "sealed", TargetID: id,
		Meta: map[string]any{"author": d.AuthorID}})
	// Solo a quienes tenían acceso: un admin no tiene por qué saber que existía (§6.1). La bandeja muestra solo los avisos de áreas de las
	// que se es miembro: el de alguien de otra área queda guardado sin verse.
	s.notify(ctx, d.WsID, u.ID, holders, "sealed_purged", payload{Title: d.Slug, Actor: u.FullName})
	return nil
}

// UnlockVault abre un sellado compartido con u con su clave de bóveda (§6.2): queda abierto con
// el permiso que le dieron. Comparte el tope de intentos con la contraseña del documento.
func (s *Service) UnlockVault(ctx context.Context, u repo.User, session, id, vaultKey string) error {
	d, err := s.store.SealedByID(ctx, u.ID, id)
	if err != nil {
		return err
	}
	if d.Grant == "" {
		return ErrInvalid // ve el documento por otro camino: no tiene una DEK envuelta para su bóveda
	}
	key := id + ":" + u.ID
	if err := s.allow(key); err != nil {
		return err
	}
	v, err := s.store.VaultOf(ctx, u.ID)
	if errors.Is(err, repo.ErrNotFound) {
		return ErrNoVault
	} else if err != nil {
		return err
	}
	k, err := s.store.SealedKeyOf(ctx, id, "user", u.ID)
	if err != nil {
		return err
	}
	dek, err := crypto.OpenWithVault(ctx, vaultKey, v.Salt, v.PrivEnc, vaultAAD(u.ID), v.Pub, k.Wrapped)
	if err != nil && !errors.Is(err, crypto.ErrOpen) {
		s.giveBack(key) // el tope de Argon2 lleno o el pedido cancelado: no se probó la clave
		return err
	}
	if err != nil {
		s.audit.Record(ctx, audit.Event{Action: audit.SealedUnlockFailed, WsID: d.WsID, TargetType: "sealed", TargetID: id, Meta: map[string]any{"by": "vault"}})
		return ErrWrongVaultKey
	}
	s.forget(key)
	s.remember(session, id, u.ID, dek, k.Permission == "edit")
	s.audit.Record(ctx, audit.Event{Action: audit.SealedUnlock, WsID: d.WsID, TargetType: "sealed", TargetID: id, Meta: map[string]any{"by": "vault"}})
	return nil
}

// Grants son los accesos dados en el sellado, para el autor, que es quien los da y los quita.
func (s *Service) Grants(ctx context.Context, u repo.User, id string) ([]repo.SealedGrant, error) {
	d, err := s.store.SealedByID(ctx, u.ID, id)
	if err != nil {
		return nil, err
	}
	if !d.IsAuthor {
		return nil, ErrReadOnly
	}
	return s.store.SealedGrants(ctx, id)
}

// Grant le da acceso a la persona de ese correo, de cualquier área (§6.1), o le cambia el
// permiso. Hace falta la DEK: el documento tiene que estar abierto en esta sesión. Se envuelve
// para la pública de su bóveda, así que no hace falta que esté conectada (§6.3).
func (s *Service) Grant(ctx context.Context, u repo.User, session, id, email, permission string) error {
	d, err := s.store.SealedByID(ctx, u.ID, id)
	if err != nil {
		return err
	}
	if !d.IsAuthor {
		return ErrReadOnly
	}
	if permission != "read" && permission != "edit" {
		return ErrInvalid
	}
	o, err := s.access(ctx, u, session, d)
	if err != nil {
		return err
	}
	to, err := s.store.UserByEmail(ctx, strings.TrimSpace(email))
	if errors.Is(err, repo.ErrNotFound) || err == nil && (!to.IsActive || !to.OffboardedAt.IsZero()) {
		return ErrNoUser
	} else if err != nil {
		return err
	}
	if to.ID == d.AuthorID {
		return ErrInvalid // el autor ya lo abre
	}
	v, err := s.store.VaultOf(ctx, to.ID)
	if errors.Is(err, repo.ErrNotFound) {
		return ErrNoVault
	} else if err != nil {
		return err
	}
	wrapped, err := crypto.WrapForVault(v.Pub, o.dek)
	if err != nil {
		return err
	}
	if err := s.store.PutSealedGrant(ctx, id, u.ID, repo.SealedKey{Type: "user", UserID: to.ID, Permission: permission, Wrapped: wrapped}); err != nil {
		return err
	}
	// Un permiso que cambia vale desde la próxima vez que lo abra: se cierra el que tenía abierto.
	s.close(id, to.ID)
	s.audit.Record(ctx, audit.Event{Action: audit.SealedGrant, WsID: d.WsID, TargetType: "sealed", TargetID: id,
		Meta: map[string]any{"user": to.ID, "permission": permission}})
	return nil
}

// Revoke le quita el acceso: se borra su DEK envuelta y se cierra lo que tenía abierto. La DEK
// no se rota (§6.3, decidido 2026-11-02).
func (s *Service) Revoke(ctx context.Context, u repo.User, id, userID string) error {
	d, err := s.store.SealedByID(ctx, u.ID, id)
	if err != nil {
		return err
	}
	if !d.IsAuthor {
		return ErrReadOnly
	}
	if userID == d.AuthorID {
		return ErrInvalid // quien lo heredó lo abre con ese acceso (§8.4): se quedaría afuera
	}
	if err := s.store.RevokeSealedGrant(ctx, id, userID); err != nil {
		return err
	}
	s.close(id, userID)
	s.audit.Record(ctx, audit.Event{Action: audit.SealedRevoke, WsID: d.WsID, TargetType: "sealed", TargetID: id, Meta: map[string]any{"user": userID}})
	return nil
}

// Mine son los sellados que u escribió y los que le compartieron, de todas sus áreas.
func (s *Service) Mine(ctx context.Context, u repo.User) ([]repo.MySealed, error) {
	return s.store.MySealedDocs(ctx, u.ID)
}

// SetVault crea la bóveda de u o la reemplaza si olvidó la clave (httpapi exige la sesión
// reautenticada). Lo compartido con la anterior se pierde y se vuelve a compartir (§6.3).
func (s *Service) SetVault(ctx context.Context, u repo.User, vaultKey string) (int64, error) {
	if n := utf8.RuneCountInString(vaultKey); n < minPassword {
		return 0, ErrVaultShort
	} else if n > maxPassword {
		return 0, ErrInvalid
	}
	pub, priv, salt, err := crypto.NewVault(ctx, vaultKey, vaultAAD(u.ID))
	if err != nil {
		return 0, err
	}
	lost, err := s.store.SetVault(ctx, u.ID, repo.Vault{Pub: pub, PrivEnc: priv, Salt: salt})
	if err != nil {
		return 0, err
	}
	s.audit.Record(ctx, audit.Event{Action: audit.VaultSet, TargetType: "user", TargetID: u.ID, Meta: map[string]any{"rotated": u.HasVault, "lost": lost}})
	return lost, nil
}

// ----- La DEK en memoria -----

// masterDEK desenvuelve la DEK de un sellado que abre la sesión de su autor.
func (s *Service) masterDEK(ctx context.Context, id string) ([]byte, error) {
	k, err := s.store.SealedKeyOf(ctx, id, "master", "")
	if err != nil {
		return nil, err
	}
	// Si falla es otra llave o una fila alterada: un error del servidor, no de quien pide.
	return crypto.Open(s.master.Key, k.Wrapped, keyAAD(id, "master"))
}

func (s *Service) remember(session, id, userID string, dek []byte, edit bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweep()
	s.open[openKey{session, id}] = &unlocked{dek: dek, edit: edit, user: userID, used: s.now()}
}

// unlocked devuelve la DEK abierta y renueva su plazo: cuenta la inactividad, no el tiempo total.
func (s *Service) unlocked(session, id string) (unlocked, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.open[openKey{session, id}]
	if !ok || s.now().Sub(o.used) >= unlockTTL {
		delete(s.open, openKey{session, id})
		return unlocked{}, false
	}
	o.used = s.now()
	return *o, true
}

// close olvida un documento en todas las sesiones; con userID, solo en las de esa persona.
func (s *Service) close(id, userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, o := range s.open {
		if k.page == id && (userID == "" || o.user == userID) {
			delete(s.open, k)
		}
	}
}

// sweep saca lo vencido; corre con el candado tomado, al abrir uno nuevo.
func (s *Service) sweep() {
	now := s.now()
	for k, o := range s.open {
		if now.Sub(o.used) >= unlockTTL {
			delete(s.open, k)
		}
	}
}

func (s *Service) allow(key string) error {
	if _, retry := s.tries.Take(key, maxAttempts, attemptWindow); retry > 0 {
		return RateLimitedError{RetryAfter: retry}
	}
	return nil
}

// giveBack devuelve el intento que allow descontó cuando no se llegó a probar nada.
func (s *Service) giveBack(key string) { s.tries.GiveBack(key) }

func (s *Service) forget(key string) { s.tries.Forget(key) }

// ----- Cifrado del contenido -----

// La aad ata cada caja a su lugar: una revisión no se puede presentar como otra ni como la de
// otro documento, y una DEK envuelta no sirve en otra fila (§6.3).
func revisionAAD(id string, n int) []byte { return []byte(id + ":" + strconv.Itoa(n)) }
func keyAAD(id, holder string) []byte     { return []byte(id + ":" + holder) }

// fileAAD y fileMetaAAD atan cada archivo y su nombre a su documento y a su id: uno cifrado no se
// puede hacer pasar por otro, ni de otro sellado.
func fileAAD(id, fileID string) []byte     { return []byte(id + ":file:" + fileID) }
func fileMetaAAD(id, fileID string) []byte { return []byte(id + ":file-meta:" + fileID) }

// MasterAAD es la aad de la DEK envuelta con la MASTER_KEY; la rotación (§6.5) la re-cifra.
func MasterAAD(id string) []byte    { return keyAAD(id, "master") }
func vaultAAD(userID string) []byte { return []byte("vault:" + userID) }

func seal(dek []byte, id string, n int, c Content) ([]byte, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	return crypto.Seal(dek, b, revisionAAD(id, n))
}

func open(dek []byte, id string, n int, box []byte) (Content, error) {
	b, err := crypto.Open(dek, box, revisionAAD(id, n))
	if err != nil {
		return Content{}, err
	}
	var c Content
	return c, json.Unmarshal(b, &c)
}

// ----- Avisos -----

// payload de los avisos de sellados. Title lleva la ruta, nunca el título: el aviso se guarda en
// claro y el título del documento va cifrado (§6.3).
type payload struct {
	Title  string `json:"title"`
	Actor  string `json:"actor,omitempty"`
	Sealed string `json:"sealed,omitempty"`
}

// notify avisa a to, menos a quien lo hizo.
func (s *Service) notify(ctx context.Context, wsID, actorID string, to []string, kind string, p payload) {
	b, _ := json.Marshal(p)
	ns := make([]repo.NewNotification, 0, len(to))
	seen := map[string]bool{actorID: true} // un admin que además tenía acceso recibe uno solo
	for _, id := range to {
		if !seen[id] {
			seen[id] = true
			ns = append(ns, repo.NewNotification{UserID: id, Kind: kind, Category: "account", Payload: string(b), MinRank: 1})
		}
	}
	if len(ns) == 0 {
		return
	}
	if err := s.store.AddNotifications(ctx, wsID, ns); err != nil {
		s.log.Error("sealed notice failed", "kind", kind, "err", err)
	}
}

// FileURL es la dirección de un archivo de un sellado en su Markdown. Solo sirve con el
// documento abierto en la sesión, como el resto (§6.2).
func FileURL(id, fileID string) string { return "/api/sealed/" + id + "/files/" + fileID }

type fileMeta struct {
	Name string `json:"name"`
	Mime string `json:"mime"`
}

// AddFile cifra un archivo con la DEK del documento y lo guarda (§6.1: su media también se
// cifra). Hace falta tenerlo abierto con permiso de edición, como para guardar. El nombre y el
// tipo van cifrados aparte: el nombre de un archivo ya dice algo del contenido.
func (s *Service) AddFile(ctx context.Context, u repo.User, session, id, filename string, body io.Reader) (File, error) {
	d, err := s.store.SealedByID(ctx, u.ID, id)
	if err != nil {
		return File{}, err
	}
	o, err := s.access(ctx, u, session, d)
	if err != nil {
		return File{}, err
	}
	if !o.edit {
		return File{}, ErrReadOnly
	}
	name, mime, data, err := s.files.ReadUpload(filename, body)
	if err != nil {
		return File{}, err
	}
	f := File{ID: ulid.Make().String(), Name: name, Mime: mime}
	box, err := crypto.Seal(o.dek, data, fileAAD(id, f.ID))
	if err != nil {
		return File{}, err
	}
	meta, _ := json.Marshal(fileMeta{Name: name, Mime: mime})
	metaBox, err := crypto.Seal(o.dek, meta, fileMetaAAD(id, f.ID))
	if err != nil {
		return File{}, err
	}
	if err := s.files.PutEncrypted(d.WsID, d.AuthorID, f.ID, box); err != nil {
		return File{}, err
	}
	if err := s.store.AddSealedMedia(ctx, repo.SealedMedia{ID: f.ID, PageID: id, Meta: metaBox, Size: int64(len(data))}, u.ID); err != nil {
		_ = s.files.Remove(d.WsID, f.ID)
		return File{}, err
	}
	return f, nil
}

// OpenFile descifra un archivo de un documento abierto en esta sesión; con permiso de lectura
// alcanza. Uno de otro sellado es el 404 de siempre.
func (s *Service) OpenFile(ctx context.Context, u repo.User, session, id, fileID string) (File, []byte, error) {
	d, err := s.store.SealedByID(ctx, u.ID, id)
	if err != nil {
		return File{}, nil, err
	}
	o, err := s.access(ctx, u, session, d)
	if err != nil {
		return File{}, nil, err
	}
	m, err := s.store.SealedMediaOf(ctx, id, fileID)
	if err != nil {
		return File{}, nil, err
	}
	f, err := openMeta(o.dek, id, m)
	if err != nil {
		return File{}, nil, err
	}
	box, err := s.files.ReadEncrypted(m.WsID, m.ID)
	if err != nil {
		return File{}, nil, err
	}
	data, err := crypto.Open(o.dek, box, fileAAD(id, m.ID))
	return f, data, err
}

func openMeta(dek []byte, id string, m repo.SealedMedia) (File, error) {
	raw, err := crypto.Open(dek, m.Meta, fileMetaAAD(id, m.ID))
	if err != nil {
		return File{}, err
	}
	var meta fileMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return File{}, err
	}
	return File{ID: m.ID, Name: meta.Name, Mime: meta.Mime, CreatedAt: m.CreatedAt}, nil
}

// removeFiles borra del disco los .enc de un sellado que ya no está en la base. Uno que no se
// pudo borrar es ilegible sin su DEK, y doctor lo muestra como archivo sin fila (§13.7).
func (s *Service) removeFiles(list []repo.SealedMedia) {
	for _, m := range list {
		if err := s.files.Remove(m.WsID, m.ID); err != nil {
			s.log.Warn("sealed file not removed", "file", m.ID, "err", err)
		}
	}
}
