package repo

import (
	"context"
	"database/sql"
	"time"
)

// SponsorState es la fila única de sponsor (el botón de patrocinio): la identidad de la instalación, si el autor
// ya la desbloqueó y los intentos fallidos con su espera.
type SponsorState struct {
	InstanceID     string
	UnlockedAt     time.Time // cero: el botón se muestra
	FailedAttempts int
	LockedUntil    time.Time // cero: sin espera
}

func (r *Repo) SponsorState(ctx context.Context) (SponsorState, error) {
	var s SponsorState
	var unlocked, locked sql.NullTime
	err := r.db.Read.QueryRowContext(ctx, `SELECT instance_id, unlocked_at, failed_attempts, locked_until FROM sponsor WHERE id = 1`).
		Scan(&s.InstanceID, &unlocked, &s.FailedAttempts, &locked)
	s.UnlockedAt, s.LockedUntil = unlocked.Time, locked.Time
	return s, err
}

// SaveSponsorAttempt guarda el resultado de un intento: con unlockedAt, el desbloqueo.
func (r *Repo) SaveSponsorAttempt(ctx context.Context, unlockedAt time.Time, failed int, lockedUntil time.Time) error {
	_, err := r.db.Write.ExecContext(ctx, `UPDATE sponsor SET unlocked_at = ?, failed_attempts = ?, locked_until = ? WHERE id = 1`,
		nullTime(unlockedAt), failed, nullTime(lockedUntil))
	return err
}
