package main

// Consola de administración: `kudawiki admin …` (§8.2.1).

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/athomo001/kudawiki/internal/audit"
	"github.com/athomo001/kudawiki/internal/auth"
	"github.com/athomo001/kudawiki/internal/config"
	"github.com/athomo001/kudawiki/internal/database"
	"github.com/athomo001/kudawiki/internal/repo"
)

// runAdmin es la recuperación por consola (SPEC §13.6). Escribe en la BD con el servidor
// corriendo (SQLite serializa a los dos escritores) y queda en la auditoría como el sistema
// "cli". El aviso a los superadmins llega con las notificaciones (F4).
func runAdmin(ctx context.Context, cfg config.Config, args []string) error {
	if len(args) < 2 {
		return errUsageAdmin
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
	svc, err := auth.NewService(store, audit.NewRecorder(store, time.Now, slog.New(slog.NewTextHandler(os.Stderr, nil))), time.Now)
	if err != nil {
		return err
	}
	msg, err := adminCommand(ctx, svc, args)
	if err != nil {
		return consoleError(err, cfg)
	}
	fmt.Println(msg)
	fmt.Println("recorded in the audit log")
	return nil
}

var errUsageAdmin = errors.New("usage: kudawiki admin unlock <email> | set-password <email> | create-superadmin <email> <name> | revoke-sessions --all | <email> | reset-2fa <email>")

// adminCommand corre un subcomando de `kudawiki admin` y devuelve qué decirle a quien opera.
func adminCommand(ctx context.Context, svc *auth.Service, args []string) (string, error) {
	cmd, email := args[0], args[1]
	switch {
	case cmd == "unlock" && len(args) == 2:
		return email + " can log in again", svc.UnlockLogin(ctx, email)
	case cmd == "set-password" && len(args) == 2:
		password, err := readPassword()
		if err != nil {
			return "", err
		}
		return "password set for " + email + "; their sessions were closed", svc.SetPassword(ctx, email, password)
	case cmd == "create-superadmin" && len(args) >= 3:
		password, err := readPassword()
		if err != nil {
			return "", err
		}
		return "superadmin created: " + email, svc.CreateEmergencySuperadmin(ctx, email, strings.Join(args[2:], " "), password)
	case cmd == "reset-2fa" && len(args) == 2:
		return "2FA removed for " + email + "; if it is required for them, they will set it up at their next login", svc.Reset2FA(ctx, email)
	case cmd == "revoke-sessions" && len(args) == 2:
		if email == "--all" {
			email = ""
		}
		n, err := svc.RevokeSessions(ctx, email)
		return fmt.Sprintf("sessions closed: %d", n), err
	}
	return "", errUsageAdmin
}

// consoleError traduce los errores de dominio a un mensaje legible: el código del error no le
// dice nada a quien instala u opera.
func consoleError(err error, cfg config.Config) error {
	switch {
	case errors.Is(err, repo.ErrNotFound):
		return errors.New("there is no person with that email")
	case errors.Is(err, auth.ErrEmailTaken):
		return errors.New("that email already has an account: use `kudawiki admin set-password`")
	case errors.Is(err, auth.ErrInvalidUser):
		return errors.New("a valid email and a name are required")
	case errors.Is(err, auth.ErrPasswordTooShort):
		// El mínimo puede ser mayor si el superadmin lo subió desde el panel (§8.1).
		return fmt.Errorf("password rejected: it is shorter than the site minimum (%d characters or more)", auth.MinPasswordLength)
	case errors.Is(err, auth.ErrPasswordCommon):
		return errors.New("password rejected: it is in the list of common passwords, choose another")
	}
	return err
}
