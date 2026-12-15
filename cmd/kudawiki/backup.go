package main

// Respaldos: la configuración del archivo, los avisos y `kudawiki backup|restore` (§13.3).

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/athomo001/kudawiki/internal/audit"
	"github.com/athomo001/kudawiki/internal/backup"
	"github.com/athomo001/kudawiki/internal/backups"
	"github.com/athomo001/kudawiki/internal/config"
	"github.com/athomo001/kudawiki/internal/database"
	"github.com/athomo001/kudawiki/internal/jobs"
	"github.com/athomo001/kudawiki/internal/mail"
	"github.com/athomo001/kudawiki/internal/repo"
)

func backupFixed(cfg config.Config) (backups.Fixed, error) {
	b := cfg.Backup
	f := backups.Fixed{Set: b.Set}
	f.Time, f.KeepDaily, f.KeepWeekly, f.KeepMonthly = b.Time, b.KeepDaily, b.KeepWeekly, b.KeepMonthly
	f.Remote = backups.Remote{Endpoint: b.Remote.Endpoint, Region: b.Remote.Region, Bucket: b.Remote.Bucket, Prefix: b.Remote.Prefix,
		AccessKeyID: b.Remote.AccessKeyID, PathStyle: b.Remote.PathStyle}
	if b.Remote.SecretAccessKeyFile != "" {
		secret, err := cfg.BackupSecret()
		if err != nil {
			return f, err
		}
		f.SecretFile = secret
	}
	if b.Remote.Endpoint != "" {
		if _, err := backup.LoadKey(b.KeyFile); err != nil {
			return f, err
		}
		if _, err := backup.NewS3(b.Remote.Endpoint, b.Remote.Region, b.Remote.Bucket, b.Remote.Prefix, b.Remote.AccessKeyID,
			f.SecretFile, b.Remote.PathStyle); err != nil {
			return f, err
		}
	}
	return f, nil
}

// backupNotice avisa por correo a los superadmins que un paso del respaldo falló (§21.2.4).
func backupNotice(store *repo.Repo, mailer *mail.Service, baseURL string, logger *slog.Logger) func(ctx context.Context, step, detail string) {
	return func(ctx context.Context, step, detail string) {
		if on, err := mailer.Enabled(ctx); err != nil || !on {
			return
		}
		users, err := store.ListUsers(ctx)
		if err != nil {
			logger.Error("backup notice", "err", err)
			return
		}
		for _, u := range users {
			if !u.IsGlobalAdmin || !u.IsActive {
				continue
			}
			if err := mailer.Enqueue(ctx, mail.Message{To: u.Email, Lang: u.Locale, Template: "backup_failed",
				URL: strings.TrimSuffix(baseURL, "/") + "/admin/health", Vars: map[string]string{"name": u.FullName},
				Lines: []mail.Line{{Template: step, Vars: map[string]string{"detail": detail}}}}); err != nil {
				logger.Error("backup notice", "err", err)
			}
		}
	}
}

// runBackupCommand es `backup`, `backup verify <file>` y `backup keygen`.
func runBackupCommand(ctx context.Context, cfg config.Config, args []string) error {
	switch {
	case len(args) == 0:
		return runBackup(ctx, cfg)
	case len(args) == 1 && args[0] == "keygen":
		if err := backup.GenerateKey(cfg.Backup.KeyFile); err != nil {
			return err
		}
		fmt.Println("backup key created:", cfg.Backup.KeyFile)
		fmt.Println("keep a copy of it apart from the backups, like the master key: without it the offsite copies cannot be read")
		return nil
	case len(args) == 2 && args[0] == "verify":
		return runBackupVerify(ctx, cfg, args[1])
	}
	return errors.New("usage: kudawiki backup | backup verify <file> | backup keygen")
}

// runBackupVerify prueba restaurar un respaldo en una carpeta temporal (§21.2.4). Si la base de
// la instalación existe y está al día, deja el resultado para el panel y la auditoría.
func runBackupVerify(ctx context.Context, cfg config.Config, file string) error {
	key, _ := backup.LoadKey(cfg.Backup.KeyFile) // solo hace falta para un .enc; CheckBackup lo dice
	tmp := cfg.BackupDir()
	// #nosec G703 -- ruta que da quien opera la CLI, no un usuario de la wiki
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return err
	}
	res, checkErr := jobs.CheckBackup(ctx, file, key, tmp)
	// #nosec G703 -- ruta que da quien opera la CLI, no un usuario de la wiki
	if _, err := os.Stat(cfg.DBPath()); err == nil {
		if db, err := database.Open(cfg.DBPath()); err == nil {
			defer db.Close()
			if pending, err := db.Pending(ctx); err == nil && len(pending) == 0 {
				store := repo.New(db)
				run := jobs.JobRun{At: time.Now(), File: filepath.Base(file), Source: "cli", Events: res.Events, OK: checkErr == nil}
				action := audit.BackupVerify
				if checkErr != nil {
					run.Error, action = checkErr.Error(), audit.BackupFailed
				}
				jobs.SaveRun(ctx, store, jobs.BackupVerifyJob, run)
				audit.NewRecorder(store, time.Now, slog.New(slog.NewTextHandler(os.Stderr, nil))).Record(ctx, audit.Event{Action: action,
					TargetType: "backup", TargetID: filepath.Base(file), System: "cli", Meta: map[string]any{"ok": checkErr == nil, "step": jobs.BackupVerifyJob}})
			}
		}
	}
	if checkErr != nil {
		return fmt.Errorf("the backup does not restore: %w", checkErr)
	}
	m := res.Manifest
	fmt.Printf("backup ok: %s backup from %s, schema %d, %d files; integrity_check ok; audit chain ok (%d events)\n",
		m.Kind, m.CreatedAt.Format(time.RFC3339), m.Schema, len(m.Files), res.Events)
	return nil
}

// runBackup hace un respaldo ahora (SPEC §13.3) y lo verifica. La MASTER_KEY no va adentro.
func runBackup(ctx context.Context, cfg config.Config) error {
	// #nosec G703 -- ruta que da quien opera la CLI, no un usuario de la wiki
	if _, err := os.Stat(cfg.DBPath()); err != nil {
		return fmt.Errorf("no database at %s (run `kudawiki init` first)", cfg.DBPath())
	}
	db, err := database.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer db.Close()
	path, err := backup.Create(ctx, db.Read, cfg.StorageDir(), cfg.BackupDir(), backup.Manual, time.Now())
	if err != nil {
		return err
	}
	m, err := backup.Verify(path)
	if err != nil {
		return fmt.Errorf("the backup was written but does not verify: %w", err)
	}
	// Con el esquema al día queda en la auditoría; con migraciones pendientes la tabla puede no existir.
	if pending, err := db.Pending(ctx); err == nil && len(pending) == 0 {
		rec := audit.NewRecorder(repo.New(db), time.Now, slog.New(slog.NewTextHandler(os.Stderr, nil)))
		rec.Record(ctx, audit.Event{Action: audit.BackupRun, TargetType: "backup", TargetID: filepath.Base(path), System: "cli",
			Meta: map[string]any{"kind": string(backup.Manual)}})
	}
	fmt.Printf("backup ok: %s (%d files, schema %d)\n", path, len(m.Files), m.Schema)
	fmt.Println("the master key is not in the backup: keep a copy of it separately")
	return nil
}

// runRestore pone un respaldo en lugar de la base y de storage/ (SPEC §13.3). Lo que había
// queda aparte en before-restore-<hora>. Con el servidor corriendo, no: la base cambiaría bajo
// sus pies.
func runRestore(cfg config.Config, file string) error {
	if file == "" {
		return errors.New("usage: kudawiki restore <file>")
	}
	_, err := restoreFile(cfg, file)
	return err
}

// restorePending restaura el respaldo que marcó "Restaurar" del panel, si hay uno, antes de abrir
// la base. Si falla, la wiki arranca con lo que había (Restore no toca nada hasta tener todo
// verificado) y el panel muestra el error.
func restorePending(cfg config.Config, logger *slog.Logger) *jobs.JobRun {
	file, ok, err := backup.TakePending(cfg.BackupDir())
	if !ok && err == nil {
		return nil
	}
	run := &jobs.JobRun{At: time.Now(), File: filepath.Base(file)}
	if err == nil {
		_, err = restoreFile(cfg, file)
	}
	if run.OK = err == nil; err != nil {
		run.Error = err.Error()
		logger.Error("restore from the panel failed", "file", run.File, "err", err)
	} else {
		logger.Info("restored a backup from the panel", "file", run.File)
	}
	return run
}

// restoreFile es lo común de `kudawiki restore` y de "Restaurar" del panel.
func restoreFile(cfg config.Config, file string) (backup.Manifest, error) {
	if used, err := backup.InUse(cfg.DBPath()); err != nil {
		return backup.Manifest{}, err
	} else if used {
		return backup.Manifest{}, errors.New("the database is in use: stop `kudawiki serve` (or the container) before restoring")
	}
	if strings.HasSuffix(file, backup.EncSuffix) {
		// La copia del destino externo: se descifra al lado con la llave de respaldo (§13.3).
		key, err := backup.LoadKey(cfg.Backup.KeyFile)
		if err != nil {
			return backup.Manifest{}, err
		}
		plain := strings.TrimSuffix(file, backup.EncSuffix)
		if err := backup.DecryptFile(file, plain, key); err != nil {
			return backup.Manifest{}, err
		}
		defer os.Remove(plain)
		file = plain
	}
	m, previous, err := backup.Restore(file, cfg.DBPath(), cfg.StorageDir(), database.Latest())
	if err != nil {
		return backup.Manifest{}, err
	}
	fmt.Printf("restored %s backup from %s (%d files, schema %d)\n", m.Kind, m.CreatedAt.Format(time.RFC3339), len(m.Files), m.Schema)
	if previous != "" {
		fmt.Printf("what was there before is in %s\n", previous)
	}
	if m.Schema < database.Latest() {
		fmt.Println("the backup has an older schema: the next `kudawiki serve` will migrate it (after its own backup)")
	}
	fmt.Println("check it with: kudawiki audit verify")
	return m, nil
}
