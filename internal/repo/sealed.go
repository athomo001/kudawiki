package repo

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"
)

// Sellados (SPEC §6, ADR-0004, ADR-0011). No se leen con un Scope: quien abre uno puede no ser
// miembro de su área (las personas con acceso, F7.2), así que la vía es
// aparte y con nombre propio, como la de los artículos compartidos (ADR-0010). La regla de quién
// lo ve está una sola vez, en sealedVisible.

// SealedDoc es un sellado con lo que se guarda en claro y la relación de quien pregunta con él.
type SealedDoc struct {
	ID, WsID, WsSlug, WsName, Slug string
	Personal                       bool
	AuthorID, Author               string
	UpdatedBy                      string
	UpdatedAt                      time.Time
	Revision                       int
	IsAuthor                       bool
	IsMember                       bool   // quien pregunta es del área: sus [[enlaces]] le sirven
	HasPassword                    bool   // false: lo abre la sesión de su autor (§6.2)
	Grant                          string // "", read o edit: el acceso dado a esa persona (F7.2)
}

// SealedKey es una DEK envuelta. Salt solo en la de contraseña.
type SealedKey struct {
	Type, UserID, Permission string
	Salt, Wrapped            []byte
	KeyVersion               int
}

type SealedRevision struct {
	Number    int
	Payload   []byte
	CreatedBy string
	CreatedAt time.Time
}

// NewSealed es un sellado nuevo con su revisión 1 y sus llaves.
type NewSealed struct {
	ID, Slug, AuthorID string
	Payload            []byte
	Keys               []SealedKey
}

// SealedRef es un sellado en el menú del área, para quien lo puede ver: el título va cifrado.
type SealedRef struct {
	ID, Slug, Author string
	Mine             bool // false: se lo compartieron
}

// sealedVisible: quien pregunta (?1) es el autor, aunque ya no esté en el área (un sellado es de la
// persona, §6.1), o tiene un acceso dado, también por persona (§8.3.3). Nadie más, tampoco un admin ni el superadmin, sabe que
// existe (§3.3, §6.1).
const sealedVisible = ` (sp.author_id = ?1
	OR EXISTS (SELECT 1 FROM sealed_keys g WHERE g.page_id = sp.id AND g.holder_type = 'user' AND g.holder_user_id = ?1))`

const sealedFrom = ` FROM sealed_pages sp
	JOIN workspaces w ON w.id = sp.workspace_id
	JOIN users a ON a.id = sp.author_id
	JOIN users ub ON ub.id = sp.updated_by
	LEFT JOIN workspace_members m ON m.workspace_id = sp.workspace_id AND m.user_id = ?1`

// SealedByID es el sellado si quien pregunta lo puede ver; si no, ErrNotFound, igual que si no existiera.
func (r *Repo) SealedByID(ctx context.Context, userID, id string) (SealedDoc, error) {
	var d SealedDoc
	err := r.db.Read.QueryRowContext(ctx,
		`SELECT sp.id, w.id, w.slug, w.name, sp.slug, w.kind = 'personal', sp.author_id, a.full_name, ub.full_name, sp.updated_at,
		   sp.current_revision, sp.author_id = ?1, m.user_id IS NOT NULL,
		   EXISTS (SELECT 1 FROM sealed_keys k WHERE k.page_id = sp.id AND k.holder_type = 'password'),
		   COALESCE((SELECT g.permission FROM sealed_keys g WHERE g.page_id = sp.id AND g.holder_type = 'user' AND g.holder_user_id = ?1), '')`+
			sealedFrom+` WHERE sp.id = ?2 AND`+sealedVisible, userID, id).
		Scan(&d.ID, &d.WsID, &d.WsSlug, &d.WsName, &d.Slug, &d.Personal, &d.AuthorID, &d.Author, &d.UpdatedBy, &d.UpdatedAt,
			&d.Revision, &d.IsAuthor, &d.IsMember, &d.HasPassword, &d.Grant)
	if errors.Is(err, sql.ErrNoRows) {
		return SealedDoc{}, ErrNotFound
	}
	return d, err
}

// SealedInArea son los sellados del área de s que quien pregunta puede ver, para su menú.
func (r *Repo) SealedInArea(ctx context.Context, s Scope, userID string) ([]SealedRef, error) {
	rows, err := r.db.Read.QueryContext(ctx,
		`SELECT sp.id, sp.slug, a.full_name, sp.author_id = ?1`+sealedFrom+` WHERE sp.workspace_id = ?2 AND`+sealedVisible+` ORDER BY sp.slug`,
		userID, s.WsID)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (SealedRef, error) {
		var ref SealedRef
		return ref, row.Scan(&ref.ID, &ref.Slug, &ref.Author, &ref.Mine)
	})
}

// CreateSealed guarda el sellado en el área de s, con su revisión 1 y sus llaves. Una ruta que ya
// usa otro sellado de la misma persona da ErrConflict.
func (r *Repo) CreateSealed(ctx context.Context, s Scope, d NewSealed) error {
	tx, err := r.db.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO sealed_pages (id, workspace_id, slug, author_id, updated_by) VALUES (?, ?, ?, ?, ?)`,
		d.ID, s.WsID, d.Slug, d.AuthorID, d.AuthorID); err != nil {
		return conflict(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO sealed_revisions (page_id, revision_number, payload, created_by) VALUES (?, 1, ?, ?)`,
		d.ID, d.Payload, d.AuthorID); err != nil {
		return err
	}
	for _, k := range d.Keys {
		if err := insertSealedKey(ctx, tx, d.ID, d.AuthorID, k); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func insertSealedKey(ctx context.Context, tx *sql.Tx, pageID, grantedBy string, k SealedKey) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO sealed_keys (page_id, holder_type, holder_user_id, permission, kdf_salt, wrapped_dek, key_version, granted_by)
		 VALUES (?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?)`,
		pageID, k.Type, k.UserID, cmpOr(k.Permission, "read"), k.Salt, k.Wrapped, max(k.KeyVersion, 1), grantedBy)
	return err
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// SealedKeyOf es la DEK envuelta de un tipo (y de una persona, para "user").
func (r *Repo) SealedKeyOf(ctx context.Context, pageID, holderType, userID string) (SealedKey, error) {
	var k SealedKey
	err := r.db.Read.QueryRowContext(ctx,
		`SELECT holder_type, COALESCE(holder_user_id, ''), permission, kdf_salt, wrapped_dek, key_version FROM sealed_keys
		 WHERE page_id = ? AND holder_type = ? AND IFNULL(holder_user_id, '') = ?`, pageID, holderType, userID).
		Scan(&k.Type, &k.UserID, &k.Permission, &k.Salt, &k.Wrapped, &k.KeyVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return SealedKey{}, ErrNotFound
	}
	return k, err
}

// SealedRevisionOf es una revisión cifrada; n = 0, la vigente.
func (r *Repo) SealedRevisionOf(ctx context.Context, pageID string, n int) (SealedRevision, error) {
	var rev SealedRevision
	err := r.db.Read.QueryRowContext(ctx,
		`SELECT r.revision_number, r.payload, u.full_name, r.created_at FROM sealed_revisions r JOIN users u ON u.id = r.created_by
		 WHERE r.page_id = ? AND r.revision_number = CASE WHEN ? > 0 THEN ? ELSE (SELECT current_revision FROM sealed_pages WHERE id = r.page_id) END`,
		pageID, n, n).Scan(&rev.Number, &rev.Payload, &rev.CreatedBy, &rev.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return SealedRevision{}, ErrNotFound
	}
	return rev, err
}

// SealedHistory son las revisiones, la más nueva primero, sin el contenido cifrado.
func (r *Repo) SealedHistory(ctx context.Context, pageID string) ([]SealedRevision, error) {
	rows, err := r.db.Read.QueryContext(ctx,
		`SELECT r.revision_number, u.full_name, r.created_at FROM sealed_revisions r JOIN users u ON u.id = r.created_by
		 WHERE r.page_id = ? ORDER BY r.revision_number DESC`, pageID)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (SealedRevision, error) {
		var rev SealedRevision
		return rev, row.Scan(&rev.Number, &rev.CreatedBy, &rev.CreatedAt)
	})
}

// SaveSealed agrega la revisión base+1. Si otra persona guardó antes, ErrConflict sin tocar nada:
// el payload ya va atado a su número de revisión (aad), así que no se puede correr a la siguiente.
func (r *Repo) SaveSealed(ctx context.Context, pageID, actorID string, base int, payload []byte) error {
	tx, err := r.db.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE sealed_pages SET current_revision = current_revision + 1, updated_by = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND current_revision = ?`, actorID, pageID, base)
	if errors.Is(affected(res, err), ErrNotFound) {
		return ErrConflict
	} else if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO sealed_revisions (page_id, revision_number, payload, created_by) VALUES (?, ?, ?, ?)`,
		pageID, base+1, payload, actorID); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteSealed borra el sellado para siempre (§6.1): página, revisiones y todas sus DEK envueltas
// en una transacción, con secure_delete para que SQLite pise lo borrado, y después un checkpoint
// del WAL para que no quede ahí. Sin las DEK, cualquier resto es ilegible (crypto-shredding).
func (r *Repo) DeleteSealed(ctx context.Context, pageID string) error {
	// La conexión de escritura es una sola: el PRAGMA vale para la transacción que sigue. Se
	// apaga después del Rollback (los defer corren al revés): con la transacción abierta, otro
	// ExecContext esperaría la conexión para siempre.
	if _, err := r.db.Write.ExecContext(ctx, `PRAGMA secure_delete = ON`); err != nil {
		return err
	}
	defer r.db.Write.ExecContext(context.WithoutCancel(ctx), `PRAGMA secure_delete = OFF`)
	tx, err := r.db.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`DELETE FROM sealed_keys WHERE page_id = ?`,
		`DELETE FROM sealed_revisions WHERE page_id = ?`,
		`DELETE FROM sealed_media WHERE page_id = ?`, // los .enc los borra quien llama, confirmado esto
	} {
		if _, err := tx.ExecContext(ctx, q, pageID); err != nil {
			return err
		}
	}
	if err := affected(tx.ExecContext(ctx, `DELETE FROM sealed_pages WHERE id = ?`, pageID)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, err = r.db.Write.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}

// ----- Bóveda y accesos (§6.3, F7.2) -----

// Vault es la bóveda de una persona: su pública y la privada cifrada con su clave de bóveda.
type Vault struct{ Pub, PrivEnc, Salt []byte }

// VaultOf es la bóveda de la persona; ErrNotFound si no la configuró.
func (r *Repo) VaultOf(ctx context.Context, userID string) (Vault, error) {
	var v Vault
	err := r.db.Read.QueryRowContext(ctx,
		`SELECT vault_pubkey, vault_privkey_enc, vault_salt FROM users WHERE id = ? AND vault_pubkey IS NOT NULL`, userID).
		Scan(&v.Pub, &v.PrivEnc, &v.Salt)
	if errors.Is(err, sql.ErrNoRows) {
		return Vault{}, ErrNotFound
	}
	return v, err
}

// SetVault guarda una bóveda nueva. Las DEK envueltas para la anterior ya no abren con esta: se
// borran, y quien compartió vuelve a hacerlo (§6.3). Devuelve cuántos accesos se perdieron.
func (r *Repo) SetVault(ctx context.Context, userID string, v Vault) (int64, error) {
	tx, err := r.db.Write.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := affected(tx.ExecContext(ctx, `UPDATE users SET vault_pubkey = ?, vault_privkey_enc = ?, vault_salt = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`, v.Pub, v.PrivEnc, v.Salt, userID)); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM sealed_keys WHERE holder_type = 'user' AND holder_user_id = ?`, userID)
	if err != nil {
		return 0, err
	}
	lost, _ := res.RowsAffected()
	return lost, tx.Commit()
}

// SealedGrant es un acceso dado a una persona.
type SealedGrant struct {
	UserID, Name, Email, Permission string
	CreatedAt                       time.Time
}

// SealedGrants son los accesos dados en el sellado, por nombre. Sin el de su autor: quien lo heredó
// conserva el suyo, que es con el que lo abre (§8.4), y no se lo puede quitar.
func (r *Repo) SealedGrants(ctx context.Context, pageID string) ([]SealedGrant, error) {
	rows, err := r.db.Read.QueryContext(ctx,
		`SELECT u.id, u.full_name, u.email, k.permission, k.created_at FROM sealed_keys k JOIN users u ON u.id = k.holder_user_id
		 JOIN sealed_pages s ON s.id = k.page_id
		 WHERE k.page_id = ? AND k.holder_type = 'user' AND k.holder_user_id <> s.author_id ORDER BY u.full_name`, pageID)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (SealedGrant, error) {
		var g SealedGrant
		return g, row.Scan(&g.UserID, &g.Name, &g.Email, &g.Permission, &g.CreatedAt)
	})
}

// PutSealedGrant da el acceso o cambia su permiso. Cambiarlo conserva la fila: su lugar en el orden
// en que se compartió decide quién hereda el documento (§8.4).
func (r *Repo) PutSealedGrant(ctx context.Context, pageID, grantedBy string, k SealedKey) error {
	_, err := r.db.Write.ExecContext(ctx,
		`INSERT INTO sealed_keys (page_id, holder_type, holder_user_id, permission, wrapped_dek, granted_by) VALUES (?, 'user', ?, ?, ?, ?)
		 ON CONFLICT (page_id, holder_type, IFNULL(holder_user_id, '')) DO UPDATE SET
		   permission = excluded.permission, wrapped_dek = excluded.wrapped_dek, granted_by = excluded.granted_by`,
		pageID, k.UserID, k.Permission, k.Wrapped, grantedBy)
	return err
}

// sealedHeir es quién recibe el sellado s si su autor se va (§8.4): entre las personas activas con
// acceso, la primera a la que se le compartió de las que pueden editar; si ninguna puede, la primera
// de las que leen. NULL si no se compartió con nadie.
const sealedHeir = `(SELECT k.holder_user_id FROM sealed_keys k JOIN users h ON h.id = k.holder_user_id
	WHERE k.page_id = s.id AND k.holder_type = 'user' AND h.is_active = 1 AND h.id <> s.author_id
	ORDER BY k.permission = 'edit' DESC, k.created_at, k.rowid LIMIT 1)`

// SealedInheritance es un sellado que pasó a otra persona en una baja.
type SealedInheritance struct {
	PageID, Slug, WsID, To string
	From                   string   // el área de donde salió, si cambió de lugar
	Files                  []string // los archivos que hay que llevar de From a WsID
}

// inheritSealed pasa los sellados compartidos de la persona a quien los hereda, con sus llaves,
// historia y demás accesos. No hace falta descifrar nada: quien hereda ya tiene su DEK envuelta, o
// lo abre su sesión. Los del espacio personal, que se borra, y los de un área de la que quien hereda
// no es, pasan al espacio personal de quien hereda.
func inheritSealed(ctx context.Context, tx *sql.Tx, userID string) ([]SealedInheritance, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, slug, workspace_id, heir,
		  kind = 'area' AND EXISTS (SELECT 1 FROM workspace_members m WHERE m.workspace_id = t.workspace_id AND m.user_id = t.heir)
		FROM (SELECT s.id, s.slug, s.workspace_id, w.kind, `+sealedHeir+` AS heir
		  FROM sealed_pages s JOIN workspaces w ON w.id = s.workspace_id WHERE s.author_id = ?) t
		WHERE heir IS NOT NULL ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	type found struct {
		SealedInheritance
		stays bool
	}
	list, err := collect(rows, func(row scanner) (found, error) {
		var f found
		return f, row.Scan(&f.PageID, &f.Slug, &f.WsID, &f.To, &f.stays)
	})
	if err != nil {
		return nil, err
	}
	out := make([]SealedInheritance, 0, len(list))
	for _, f := range list {
		i := f.SealedInheritance
		if !f.stays {
			i.From = i.WsID
			if i.WsID, err = ensurePersonal(ctx, tx, i.To); err != nil {
				return nil, err
			}
			if i.Files, err = returningIDs(ctx, tx, `SELECT id FROM sealed_media WHERE page_id = ?`, i.PageID); err != nil {
				return nil, err
			}
		}
		// La ruta es única por persona y área: si quien hereda ya la usa, se le agrega un número.
		base := i.Slug
		for n := 2; ; n++ {
			var taken bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sealed_pages WHERE workspace_id = ? AND author_id = ? AND slug = ?)`,
				i.WsID, i.To, i.Slug).Scan(&taken); err != nil {
				return nil, err
			}
			if !taken {
				break
			}
			i.Slug = base + "-" + strconv.Itoa(n)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE sealed_pages SET author_id = ?, workspace_id = ?, slug = ? WHERE id = ?`,
			i.To, i.WsID, i.Slug, i.PageID); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE sealed_keys SET permission = 'edit' WHERE page_id = ? AND holder_user_id = ?`, i.PageID, i.To); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, nil
}

// RevokeSealedGrant borra la DEK envuelta de esa persona; ErrNotFound si no tenía acceso.
func (r *Repo) RevokeSealedGrant(ctx context.Context, pageID, userID string) error {
	return affected(r.db.Write.ExecContext(ctx,
		`DELETE FROM sealed_keys WHERE page_id = ? AND holder_type = 'user' AND holder_user_id = ?`, pageID, userID))
}

// SealedHolders son quienes tienen un acceso dado al sellado.
func (r *Repo) SealedHolders(ctx context.Context, pageID string) ([]string, error) {
	rows, err := r.db.Read.QueryContext(ctx, `SELECT holder_user_id FROM sealed_keys WHERE page_id = ? AND holder_type = 'user'`, pageID)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (string, error) {
		var id string
		return id, row.Scan(&id)
	})
}

// MySealed es un sellado propio o compartido conmigo, de cualquier área (§14.4 /me/sealed).
type MySealed struct {
	ID, Slug, WsSlug, WsName string
	Personal                 bool
	Author                   string
	Access                   string // author, read o edit
	UpdatedAt                time.Time
}

// MySealedDocs son los sellados de la persona, también los de áreas donde ya no está, y los que le
// compartieron.
func (r *Repo) MySealedDocs(ctx context.Context, userID string) ([]MySealed, error) {
	rows, err := r.db.Read.QueryContext(ctx,
		`SELECT sp.id, sp.slug, w.slug, w.name, w.kind = 'personal', a.full_name,
		   CASE WHEN sp.author_id = ?1 THEN 'author' ELSE g.permission END, sp.updated_at
		 FROM sealed_pages sp JOIN workspaces w ON w.id = sp.workspace_id JOIN users a ON a.id = sp.author_id
		 LEFT JOIN sealed_keys g ON g.page_id = sp.id AND g.holder_type = 'user' AND g.holder_user_id = ?1
		 WHERE sp.author_id = ?1 OR g.page_id IS NOT NULL
		 ORDER BY sp.updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (MySealed, error) {
		var m MySealed
		return m, row.Scan(&m.ID, &m.Slug, &m.WsSlug, &m.WsName, &m.Personal, &m.Author, &m.Access, &m.UpdatedAt)
	})
}

// SealedMedia es un archivo de un sellado (F7.6): en disco, ws_<WsID>/sealed/<autor>/<ID>.enc, cifrado
// con la DEK; su nombre y su tipo van en Meta, también cifrados.
type SealedMedia struct {
	ID, PageID, WsID string
	Meta             []byte
	Size             int64
	CreatedAt        time.Time
}

func (r *Repo) AddSealedMedia(ctx context.Context, m SealedMedia, uploadedBy string) error {
	return affected(r.db.Write.ExecContext(ctx,
		`INSERT INTO sealed_media (id, page_id, meta_enc, file_size_bytes, uploaded_by)
		 SELECT ?, id, ?, ?, ? FROM sealed_pages WHERE id = ?`, m.ID, m.Meta, m.Size, uploadedBy, m.PageID))
}

// SealedMediaOf es un archivo del sellado pageID. Quien llama ya comprobó que lo ve.
func (r *Repo) SealedMediaOf(ctx context.Context, pageID, id string) (SealedMedia, error) {
	m := SealedMedia{ID: id, PageID: pageID}
	err := r.db.Read.QueryRowContext(ctx,
		`SELECT s.workspace_id, m.meta_enc, m.file_size_bytes, m.created_at FROM sealed_media m
		 JOIN sealed_pages s ON s.id = m.page_id WHERE m.page_id = ? AND m.id = ?`, pageID, id).
		Scan(&m.WsID, &m.Meta, &m.Size, &m.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

// SealedMediaList son los archivos de un sellado, para borrarlos del disco.
func (r *Repo) SealedMediaList(ctx context.Context, pageID string) ([]SealedMedia, error) {
	rows, err := r.db.Read.QueryContext(ctx,
		`SELECT m.id, m.page_id, s.workspace_id, m.meta_enc, m.file_size_bytes, m.created_at FROM sealed_media m
		 JOIN sealed_pages s ON s.id = m.page_id WHERE m.page_id = ? ORDER BY m.id`, pageID)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanSealedMedia)
}

// SealedMediaInArea son los archivos de sellados de un área, para que doctor los distinga de un
// archivo sin fila (§13.7).
func (r *Repo) SealedMediaInArea(ctx context.Context, wsID string) ([]SealedMedia, error) {
	rows, err := r.db.Read.QueryContext(ctx,
		`SELECT m.id, m.page_id, s.workspace_id, m.meta_enc, m.file_size_bytes, m.created_at FROM sealed_media m
		 JOIN sealed_pages s ON s.id = m.page_id WHERE s.workspace_id = ?`, wsID)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanSealedMedia)
}

func scanSealedMedia(row scanner) (SealedMedia, error) {
	var m SealedMedia
	return m, row.Scan(&m.ID, &m.PageID, &m.WsID, &m.Meta, &m.Size, &m.CreatedAt)
}

// SealedWithoutKey son los sellados del área sin una llave para su autor, ni contraseña ni
// MASTER_KEY: no los puede abrir. Va el id y no la ruta, que solo ve el autor (§6.1).
func (r *Repo) SealedWithoutKey(ctx context.Context, wsID string) ([]string, error) {
	rows, err := r.db.Read.QueryContext(ctx,
		`SELECT id FROM sealed_pages s WHERE workspace_id = ? AND NOT EXISTS
		   (SELECT 1 FROM sealed_keys k WHERE k.page_id = s.id AND k.holder_type IN ('master', 'password')) ORDER BY id`, wsID)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (string, error) {
		var id string
		return id, row.Scan(&id)
	})
}
