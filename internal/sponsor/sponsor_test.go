package sponsor

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"log/slog"
	"regexp"
	"testing"
	"time"

	"github.com/athomo001/kudawiki/internal/audit"
	"github.com/athomo001/kudawiki/internal/database/dbtest"
	"github.com/athomo001/kudawiki/internal/repo"
)

// sign arma el token como sponsor-unlocker: "KDW1." + firma de "kudawiki:<id>" en base64url.
func sign(priv ed25519.PrivateKey, project, id string) string {
	return "KDW1." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(priv, []byte(project+":"+id)))
}

func TestUnlock(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	real := publicKey
	publicKey = pub
	t.Cleanup(func() { publicKey = real })

	ctx := context.Background()
	store := repo.New(dbtest.Open(t))
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	svc := NewService(store, audit.NewRecorder(store, func() time.Time { return now }, slog.New(slog.DiscardHandler)), func() time.Time { return now })

	id, err := svc.InstanceID(ctx)
	if err != nil || !regexp.MustCompile(`^[0-9A-Za-z]{64}$`).MatchString(id) {
		t.Fatalf("instance id = %q, %v", id, err)
	}
	if st, _ := svc.Status(ctx, false); !st.Visible || st.Level != 0 || st.InstanceID != "" {
		t.Errorf("fresh status = %+v", st)
	}
	if st, _ := svc.Status(ctx, true); st.InstanceID != id {
		t.Errorf("superadmin status = %+v", st)
	}

	good := sign(priv, "kudawiki", id)
	for _, bad := range []string{
		sign(priv, "azkin", id),            // de otro proyecto
		sign(priv, "kudawiki", id+"x"),     // de otra instalación
		"AZK1." + good[len("KDW1."):],      // otro prefijo
		good + "=",                         // otra forma de escribir la firma
		good + ".x", "KDW1.", "", "basura", // malformados
	} {
		if Verify(id, bad) {
			t.Errorf("verified %q", bad)
		}
	}
	if !Verify(id, " "+good+"\n") {
		t.Fatal("the right token did not verify")
	}

	// Tres fallos: un minuto de espera cada uno; durante la espera ni se verifica.
	for i := 1; i <= 3; i++ {
		if err := svc.Unlock(ctx, "KDW1.malo"); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("attempt %d = %v", i, err)
		}
		if err := svc.Unlock(ctx, good); !errors.As(err, new(WaitError)) {
			t.Fatalf("inside the wait = %v", err)
		}
		now = now.Add(time.Minute)
	}
	if st, _ := svc.Status(ctx, false); st.Level != 3 || !st.Visible {
		t.Errorf("after 3 failures = %+v", st)
	}
	// El cuarto: dos días, guardados en la base.
	svc.Unlock(ctx, "KDW1.malo")
	if st, _ := store.SponsorState(ctx); st.FailedAttempts != 4 || !st.LockedUntil.Equal(now.Add(48*time.Hour)) {
		t.Errorf("4th failure = %+v", st)
	}
	now = now.Add(47 * time.Hour)
	if err := svc.Unlock(ctx, good); !errors.As(err, new(WaitError)) {
		t.Fatalf("before 2 days = %v", err)
	}
	now = now.Add(time.Hour)
	if err := svc.Unlock(ctx, good); err != nil {
		t.Fatal(err)
	}
	if st, _ := svc.Status(ctx, true); st.Visible || st.InstanceID != "" {
		t.Errorf("unlocked status = %+v", st)
	}
	if st, _ := store.SponsorState(ctx); st.FailedAttempts != 0 || !st.LockedUntil.IsZero() {
		t.Errorf("unlocked state = %+v", st)
	}
	// Ya desbloqueada, nada la vuelve a mostrar.
	if err := svc.Unlock(ctx, "KDW1.malo"); err != nil {
		t.Errorf("after unlock = %v", err)
	}
}

// La llave pública incrustada es la de sponsor-unlocker.
func TestPublicKey(t *testing.T) {
	if len(publicKey) != ed25519.PublicKeySize {
		t.Fatal("bad embedded key")
	}
}
