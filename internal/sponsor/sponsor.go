// Package sponsor es el botón de patrocinio: se muestra hasta que el autor desbloquea esta
// instalación con un token que firma con su llave privada Ed25519 (la herramienta sponsor-unlocker,
// fuera del repositorio). Aquí solo está la llave pública: con ella nadie puede fabricar un token.
// La wiki nunca se limita: un token equivocado solo hace esperar al próximo intento y agranda el
// botón.
package sponsor

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/athomo001/kudawiki/internal/audit"
	"github.com/athomo001/kudawiki/internal/repo"
)

const (
	// Lo que se firma es "kudawiki:<instanceId>": un token de otro proyecto del autor no sirve acá.
	projectID   = "kudawiki"
	tokenPrefix = "KDW1"
	// URL es la página de patrocinio del autor.
	URL = "https://github.com/sponsors/athomo001"
	// Esperas del próximo intento después de un token equivocado: 1 minuto los tres primeros, y
	// 2 días desde el cuarto seguido.
	shortWait    = time.Minute
	longWait     = 48 * time.Hour
	longAfter    = 4
	maxGrowLevel = 4
)

const publicKeyPEM = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEA+VPIqxu6viS7CNexXWsugDLbD0Yk6FBELpgJ1kLbXgA=
-----END PUBLIC KEY-----`

// publicKey es variable para que las pruebas firmen con una llave propia.
var publicKey = mustPublicKey(publicKeyPEM)

func mustPublicKey(s string) ed25519.PublicKey {
	b, _ := pem.Decode([]byte(s))
	if b == nil {
		panic("sponsor: bad public key")
	}
	k, err := x509.ParsePKIXPublicKey(b.Bytes)
	if err != nil {
		panic(err)
	}
	return k.(ed25519.PublicKey)
}

var ErrInvalidToken = errors.New("invalid token")

// WaitError: hay que esperar hasta Until para volver a intentar.
type WaitError struct{ Until time.Time }

func (e WaitError) Error() string {
	return "too many failed attempts: try again after " + e.Until.Format(time.RFC3339)
}

type store interface {
	SponsorState(ctx context.Context) (repo.SponsorState, error)
	SaveSponsorAttempt(ctx context.Context, unlockedAt time.Time, failed int, lockedUntil time.Time) error
}

type Service struct {
	store store
	audit *audit.Recorder
	now   func() time.Time
}

func NewService(s store, rec *audit.Recorder, now func() time.Time) *Service {
	return &Service{store: s, audit: rec, now: now}
}

// Status es lo que ve la barra superior: si va el botón y cuánto creció (0 a 4, uno por fallo).
type Status struct {
	Visible    bool   `json:"visible"`
	Level      int    `json:"level"`
	URL        string `json:"url"`
	InstanceID string `json:"instance_id,omitempty"` // solo para el superadmin
}

func (s *Service) Status(ctx context.Context, superadmin bool) (Status, error) {
	st, err := s.store.SponsorState(ctx)
	if err != nil {
		return Status{}, err
	}
	out := Status{Visible: st.UnlockedAt.IsZero(), Level: min(st.FailedAttempts, maxGrowLevel), URL: URL}
	if superadmin && out.Visible {
		out.InstanceID = st.InstanceID
	}
	return out, nil
}

// InstanceID es la identidad de la instalación, la que el autor firma.
func (s *Service) InstanceID(ctx context.Context) (string, error) {
	st, err := s.store.SponsorState(ctx)
	return st.InstanceID, err
}

// Unlock prueba un token. Durante la espera de un fallo anterior ni lo verifica: WaitError.
// Uno equivocado suma un fallo y fija la próxima espera. Ya desbloqueada, no hace nada.
func (s *Service) Unlock(ctx context.Context, token string) error {
	st, err := s.store.SponsorState(ctx)
	if err != nil {
		return err
	}
	if !st.UnlockedAt.IsZero() {
		return nil
	}
	now := s.now()
	if now.Before(st.LockedUntil) {
		return WaitError{st.LockedUntil}
	}
	if Verify(st.InstanceID, token) {
		if err := s.store.SaveSponsorAttempt(ctx, now, 0, time.Time{}); err != nil {
			return err
		}
		s.audit.Record(ctx, audit.Event{Action: audit.SponsorUnlock, TargetType: "site", System: "cli"})
		return nil
	}
	failed := st.FailedAttempts + 1
	wait := shortWait
	if failed >= longAfter {
		wait = longWait
	}
	if err := s.store.SaveSponsorAttempt(ctx, time.Time{}, failed, now.Add(wait)); err != nil {
		return err
	}
	return fmt.Errorf("%w (attempt %d): try again after %s", ErrInvalidToken, failed, now.Add(wait).Format(time.RFC3339))
}

// Verify comprueba "KDW1.<firma>": la firma Ed25519 de "kudawiki:<instanceId>" en base64url sin
// relleno, escrita de una sola forma (la que da sponsor-unlocker).
func Verify(instanceID, token string) bool {
	prefix, enc, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok || prefix != tokenPrefix || strings.Contains(enc, ".") {
		return false
	}
	sig, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil || len(sig) != ed25519.SignatureSize || base64.RawURLEncoding.EncodeToString(sig) != enc {
		return false
	}
	return ed25519.Verify(publicKey, []byte(projectID+":"+instanceID), sig)
}
