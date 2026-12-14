package main

// Llave maestra: `kudawiki masterkey rotate|split|combine` (§6).

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/athomo001/kudawiki/internal/audit"
	"github.com/athomo001/kudawiki/internal/backup"
	"github.com/athomo001/kudawiki/internal/config"
	"github.com/athomo001/kudawiki/internal/crypto"
	"github.com/athomo001/kudawiki/internal/database"
	"github.com/athomo001/kudawiki/internal/masterkey"
	"github.com/athomo001/kudawiki/internal/repo"
)

var errUsageMasterKey = errors.New("usage: kudawiki masterkey rotate | split --shares N --threshold K | combine")

// runMasterKey rota la MASTER_KEY y la reparte o reconstruye con Shamir (SPEC §6.5). Queda en la
// auditoría como hecho desde la consola.
func runMasterKey(ctx context.Context, cfg config.Config, args []string) error {
	if len(args) == 0 {
		return errUsageMasterKey
	}
	if args[0] == "rotate" {
		// Con el servidor corriendo no: seguiría cifrando con la llave vieja filas que ya no la usan.
		if used, err := backup.InUse(cfg.DBPath()); err != nil {
			return err
		} else if used {
			return errors.New("the database is in use: stop `kudawiki serve` (or the container) before rotating the master key")
		}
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
	rec := audit.NewRecorder(store, time.Now, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	switch {
	case args[0] == "rotate" && len(args) == 1:
		return rotateMasterKey(ctx, cfg, db, store, rec)
	case args[0] == "split":
		return splitMasterKey(ctx, cfg, store, rec, args[1:])
	case args[0] == "combine" && len(args) == 1:
		return combineMasterKey(ctx, cfg, store, rec, os.Stdin)
	}
	return errUsageMasterKey
}

func rotateMasterKey(ctx context.Context, cfg config.Config, db *database.DB, store *repo.Repo, rec *audit.Recorder) error {
	r, err := masterkey.Rotate(ctx, store, cfg.MasterKeyFile, func() (string, error) {
		path, err := backup.Create(ctx, db.Read, "", cfg.BackupDir(), backup.PreRotate, time.Now())
		if err != nil {
			return "", err
		}
		_, err = backup.Verify(path)
		return path, err
	})
	if err != nil {
		return err
	}
	rec.Record(ctx, audit.Event{Action: audit.MasterKeyRotate, TargetType: "master_key", TargetID: strconv.Itoa(r.To), System: "cli",
		Meta: map[string]any{"from": r.From, "to": r.To, "resealed": r.Secrets, "backup": filepath.Base(r.Backup)}})
	fmt.Printf("master key rotated: version %d -> %d (%d secrets re-encrypted)\n", r.From, r.To, r.Secrets)
	if r.Backup != "" {
		fmt.Println("backup before rotating:", r.Backup)
	}
	fmt.Printf("the old key is in %s: keep it with the backups made before now (they need it) and remove it from this server\n", r.Old)
	fmt.Println("replace every other copy of the key; if it was split, run `kudawiki masterkey split` again and destroy the old shares")
	fmt.Println("unsubscribe links in emails sent before now stop working")
	return nil
}

// splitMasterKey imprime la llave vigente en partes de Shamir, una por línea: <x>-<hex>. Las
// instrucciones van a stderr, para que stdout tenga solo las partes.
func splitMasterKey(ctx context.Context, cfg config.Config, store *repo.Repo, rec *audit.Recorder, args []string) error {
	sf := flag.NewFlagSet("masterkey split", flag.ContinueOnError)
	shares := sf.Int("shares", 0, "how many shares")
	threshold := sf.Int("threshold", 0, "how many shares rebuild the key")
	if err := sf.Parse(args); err != nil || sf.NArg() > 0 {
		return errUsageMasterKey
	}
	mk, err := masterkey.Load(ctx, store, cfg.MasterKeyFile)
	if err != nil {
		return err
	}
	parts, err := crypto.Split(mk.Key, *shares, *threshold)
	if err != nil {
		return err
	}
	for _, p := range parts {
		fmt.Printf("%d-%x\n", p[0], p[1:])
	}
	rec.Record(ctx, audit.Event{Action: audit.MasterKeySplit, TargetType: "master_key", TargetID: strconv.Itoa(mk.Version), System: "cli",
		Meta: map[string]any{"shares": *shares, "threshold": *threshold}})
	fmt.Fprintf(os.Stderr, "give each share to a different person; any %d of them rebuild the key with `kudawiki masterkey combine`.\n", *threshold)
	fmt.Fprintln(os.Stderr, "each share is part of the key: never keep two together, on this server or next to the backups")
	return nil
}

// combineMasterKey reconstruye la llave con las partes que llegan por in, una por línea hasta una
// vacía o el final. La compara con la base antes de escribirla: con partes de menos o mal
// copiadas Shamir da otra llave sin darse cuenta.
func combineMasterKey(ctx context.Context, cfg config.Config, store *repo.Repo, rec *audit.Recorder, in io.Reader) error {
	fmt.Fprintln(os.Stderr, "paste the shares, one per line, then an empty line:")
	var parts [][]byte
	sc := bufio.NewScanner(in)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			break
		}
		x, hexY, ok := strings.Cut(line, "-")
		n, err := strconv.Atoi(x)
		y, herr := hex.DecodeString(hexY)
		if !ok || err != nil || herr != nil || n < 1 || n > 255 {
			return fmt.Errorf("share %d is not <number>-<hex>", len(parts)+1)
		}
		parts = append(parts, append([]byte{byte(n)}, y...))
	}
	if err := sc.Err(); err != nil {
		return err
	}
	key, err := crypto.Combine(parts)
	if err != nil {
		return err
	}
	mk, err := masterkey.Check(ctx, store, key)
	if errors.Is(err, masterkey.ErrUnknownKey) {
		return errors.New("the shares do not rebuild this database's key: too few, mistyped, or from another installation")
	} else if err != nil {
		return err
	}
	written := false
	if current, err := os.ReadFile(cfg.MasterKeyFile); err == nil {
		if !bytes.Equal(current, key) {
			return fmt.Errorf("%s holds a different key: move it away before writing the rebuilt one", cfg.MasterKeyFile)
		}
		fmt.Println("the shares rebuild the key, which is already at", cfg.MasterKeyFile)
	} else if err := crypto.WriteMasterKey(cfg.MasterKeyFile, key); err != nil {
		return err
	} else {
		written = true
		fmt.Println("key rebuilt and written to", cfg.MasterKeyFile)
	}
	rec.Record(ctx, audit.Event{Action: audit.MasterKeyCombine, TargetType: "master_key", TargetID: strconv.Itoa(mk.Version), System: "cli",
		Meta: map[string]any{"shares": len(parts), "written": written}})
	return nil
}
