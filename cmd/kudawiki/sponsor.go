package main

// `kudawiki sponsor`: el desbloqueo del botón de patrocinio. Fuera de la ayuda general a propósito.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/athomo001/kudawiki/internal/audit"
	"github.com/athomo001/kudawiki/internal/config"
	"github.com/athomo001/kudawiki/internal/database"
	"github.com/athomo001/kudawiki/internal/repo"
	"github.com/athomo001/kudawiki/internal/sponsor"
)

var errUsageSponsor = errors.New("usage: kudawiki sponsor status | unlock <token>")

// runSponsor escribe en la BD con el servidor corriendo, como `kudawiki admin`: SQLite serializa a
// los dos escritores y la barra superior lee el estado en cada carga.
func runSponsor(ctx context.Context, cfg config.Config, args []string) error {
	if len(args) == 0 || (args[0] == "unlock") != (len(args) == 2) || (args[0] != "unlock" && args[0] != "status") {
		return errUsageSponsor
	}
	// #nosec G703 -- ruta que da quien opera la CLI, no un usuario de la wiki
	if _, err := os.Stat(cfg.DBPath()); err != nil {
		return fmt.Errorf("no database at %s (run `kudawiki init` first)", cfg.DBPath())
	}
	db, err := database.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer db.Close()
	if pending, err := db.Pending(ctx); err != nil {
		return err
	} else if len(pending) > 0 {
		return errors.New("the database has pending migrations: start the server once to apply them")
	}
	store := repo.New(db)
	svc := sponsor.NewService(store, audit.NewRecorder(store, time.Now, slog.New(slog.NewTextHandler(os.Stderr, nil))), time.Now)
	if args[0] == "unlock" {
		if err := svc.Unlock(ctx, args[1]); err != nil {
			return err
		}
		fmt.Println("unlocked: the sponsor button is gone. Thank you!")
		return nil
	}
	st, err := store.SponsorState(ctx)
	if err != nil {
		return err
	}
	fmt.Println("instance id:", st.InstanceID)
	switch {
	case !st.UnlockedAt.IsZero():
		fmt.Println("unlocked:   ", st.UnlockedAt.Local().Format(time.DateTime))
	case time.Now().Before(st.LockedUntil):
		fmt.Printf("button:      shown; %d failed attempts, next try after %s\n", st.FailedAttempts, st.LockedUntil.Local().Format(time.DateTime))
	default:
		fmt.Printf("button:      shown; %d failed attempts\n", st.FailedAttempts)
	}
	return nil
}
