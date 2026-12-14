package repo

import (
	"context"
	"testing"

	"github.com/athomo001/kudawiki/internal/database/dbtest"
)

// §3.6: una instalación de antes del área General la recibe al arrancar, una sola vez, con el
// superadmin más antiguo de admin y el resto de lectores. Borrada después, no vuelve.
func TestEnsureDefaultArea(t *testing.T) {
	ctx := context.Background()
	r := New(dbtest.Open(t))
	count := func(q string) (n int) {
		t.Helper()
		if err := r.db.Read.QueryRow(q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// Sin superadmin todavía (antes de init): nada, y no queda anotado.
	if created, err := r.EnsureDefaultArea(ctx); err != nil || created {
		t.Fatalf("without a superadmin: %v %v", created, err)
	}
	for _, u := range []User{
		{ID: "u1", Email: "super@x.cl", FullName: "Super", IsGlobalAdmin: true, IsActive: true, Locale: "es"},
		{ID: "u2", Email: "ana@x.cl", FullName: "Ana", IsActive: true, Locale: "es"},
		{ID: "u3", Email: "beto@x.cl", FullName: "Beto", IsActive: false, Locale: "es"},
	} {
		if err := r.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	if created, err := r.EnsureDefaultArea(ctx); err != nil || !created {
		t.Fatalf("first start: %v %v", created, err)
	}
	for q, want := range map[string]int{
		`SELECT COUNT(*) FROM workspaces WHERE slug = 'general' AND everyone = 1`:         1,
		`SELECT COUNT(*) FROM workspace_members WHERE user_id = 'u1' AND role = 'admin'`:  1,
		`SELECT COUNT(*) FROM workspace_members WHERE user_id = 'u2' AND role = 'viewer'`: 1,
		`SELECT COUNT(*) FROM workspace_members WHERE user_id = 'u3'`:                     0, // desactivada
	} {
		if n := count(q); n != want {
			t.Errorf("%s: %d, want %d", q, n, want)
		}
	}
	// Una cuenta nueva entra sola (el trigger de la migración 0049).
	if err := r.CreateUser(ctx, User{ID: "u4", Email: "carla@x.cl", FullName: "Carla", IsActive: true, Locale: "es"}); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT COUNT(*) FROM workspace_members WHERE user_id = 'u4' AND role = 'viewer'`); n != 1 {
		t.Errorf("new account: %d", n)
	}
	// Borrada a propósito, el próximo arranque no la vuelve a crear.
	if _, err := r.db.Write.Exec(`DELETE FROM workspaces WHERE slug = 'general'`); err != nil {
		t.Fatal(err)
	}
	if created, err := r.EnsureDefaultArea(ctx); err != nil || created {
		t.Fatalf("second start: %v %v", created, err)
	}
	if n := count(`SELECT COUNT(*) FROM workspaces`); n != 0 {
		t.Errorf("came back: %d areas", n)
	}
}
