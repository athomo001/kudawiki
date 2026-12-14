package main

// `kudawiki migrate`: migraciones con respaldo previo (§13.6).

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/athomo001/kudawiki/internal/backup"
	"github.com/athomo001/kudawiki/internal/config"
	"github.com/athomo001/kudawiki/internal/database"
)

// runMigrateDryRun lista las migraciones pendientes sin tocar nada (SPEC §13.9). Aplicarlas es
// cosa de `serve`, que antes hace el respaldo: no hay otro camino para migrar.
func runMigrateDryRun(ctx context.Context, cfg config.Config, dryRun bool) error {
	if !dryRun {
		return errors.New("migrations are applied by `kudawiki serve`, after a backup; use `kudawiki migrate --dry-run` to list them")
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
	pending, err := db.Pending(ctx)
	if err != nil {
		return err
	}
	if len(pending) == 0 {
		fmt.Println("no pending migrations")
		return nil
	}
	fmt.Printf("%d pending migrations (a backup is made before applying them):\n", len(pending))
	for _, name := range pending {
		fmt.Println("  " + name)
	}
	return nil
}

// backupBeforeMigrate respalda la base si hay migraciones pendientes y ya tiene datos (SPEC
// §13.9). Solo la base: migrar no toca storage/. Devuelve la ruta del respaldo, o "" si no hizo
// falta.
func backupBeforeMigrate(ctx context.Context, db *database.DB, cfg config.Config, logger *slog.Logger) (string, error) {
	pending, err := db.Pending(ctx)
	if err != nil || len(pending) == 0 {
		return "", err
	}
	if v, err := database.Version(ctx, db.Read); err != nil || v == 0 {
		return "", err // base nueva: no hay nada que respaldar
	}
	path, err := backup.Create(ctx, db.Read, "", cfg.BackupDir(), backup.PreMigrate, time.Now())
	if err != nil {
		return "", fmt.Errorf("backup before migrating: %w", err)
	}
	logger.Info("backup before migrating", "file", path, "migrations", len(pending))
	// Uno por actualización, para siempre, llenaba el disco (F8-B.6): quedan los últimos tres.
	// Si no se pueden borrar los viejos, la actualización sigue igual.
	removed, err := backup.KeepLatest(cfg.BackupDir(), backup.PreMigrate, backup.KeepPreMigrate)
	if err != nil {
		logger.Warn("pruning pre-migrate backups", "err", err)
	} else if len(removed) > 0 {
		logger.Info("pre-migrate backups pruned", "removed", len(removed))
	}
	return path, nil
}
