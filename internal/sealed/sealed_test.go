package sealed

import (
	"os"
	"testing"

	"github.com/athomo001/kudawiki/internal/database/dbtest"
)

// La migración 0051 (§6.2): un sellado con contraseña pierde su copia para la llave maestra; uno
// sin contraseña, recibido en una baja y sin abrir, la conserva, o nadie lo podría abrir más.
func TestMigrationDropsMasterCopies(t *testing.T) {
	db := dbtest.Open(t)
	sql, err := os.ReadFile("../database/migrations/0051_sealed_private.sql")
	if err != nil {
		t.Fatal(err)
	}
	// La base ya está migrada: se vuelve al esquema de antes en lo que la migración toca.
	for _, q := range []string{
		`PRAGMA foreign_keys = OFF`,
		`CREATE TABLE sealed_password_resets (page_id TEXT PRIMARY KEY)`,
		`CREATE TRIGGER pages_slug_reserved_insert BEFORE INSERT ON pages BEGIN SELECT 1; END`,
		`CREATE TRIGGER pages_slug_reserved_update BEFORE UPDATE ON pages BEGIN SELECT 1; END`,
		`CREATE TRIGGER sealed_slug_reserved_insert BEFORE INSERT ON sealed_pages BEGIN SELECT 1; END`,
		`INSERT INTO sealed_keys (page_id, holder_type, kdf_salt, wrapped_dek) VALUES ('con', 'password', x'01', x'01'), ('con', 'master', NULL, x'01'), ('sin', 'master', NULL, x'01')`,
		string(sql),
	} {
		if _, err := db.Write.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var got string
	if err := db.Read.QueryRow(`SELECT group_concat(page_id || ':' || holder_type) FROM (SELECT * FROM sealed_keys ORDER BY page_id)`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "con:password,sin:master" {
		t.Errorf("keys after the migration: %s", got)
	}
}
