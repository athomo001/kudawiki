package main

// Comandos de la auditoría: la copia fuera de la wiki y `kudawiki audit export|verify` (§11).

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/athomo001/kudawiki/internal/audit"
	"github.com/athomo001/kudawiki/internal/config"
	"github.com/athomo001/kudawiki/internal/crypto"
	"github.com/athomo001/kudawiki/internal/database"
	"github.com/athomo001/kudawiki/internal/masterkey"
	"github.com/athomo001/kudawiki/internal/repo"
)

// auditSink arma el destino de la copia de la auditoría (§11.2), o nil si no hay.
func auditSink(cfg config.Config) (audit.Sink, error) {
	switch cfg.Audit.Forward {
	case "stdout":
		return audit.StdoutSink{W: os.Stdout}, nil
	case "syslog":
		return audit.NewSyslogSink(cfg.Audit.Syslog.Address, cfg.Audit.Syslog.CAFile)
	}
	return nil, nil
}

// runAudit es `audit verify` y `audit export`.
func runAudit(ctx context.Context, cfg config.Config, args []string, from, to, out string) error {
	switch {
	case len(args) == 1 && args[0] == "verify":
		return runAuditVerify(ctx, cfg)
	case len(args) == 1 && args[0] == "export":
		return runAuditExport(ctx, cfg, from, to, out)
	}
	return errors.New(`usage: kudawiki audit verify | audit export --from YYYY-MM-DD --to YYYY-MM-DD [--out file.zip]`)
}

// runAuditExport arma el paquete de evidencia (§21.2.7). Lee la base sin migrar, como verify, y
// necesita la MASTER_KEY para firmar. Queda en la auditoría como hecho desde la consola.
func runAuditExport(ctx context.Context, cfg config.Config, from, to, out string) error {
	if out == "" {
		out = "kudawiki-evidence-" + from + "-" + to + ".zip"
	}
	db, err := database.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer db.Close()
	store := repo.New(db)
	mk, err := masterkey.Load(ctx, store, cfg.MasterKeyFile)
	if err != nil {
		return err
	}
	// #nosec G703 -- ruta que da quien opera la CLI, no un usuario de la wiki
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	rep, err := audit.WriteEvidence(ctx, store, f, from, to, crypto.EvidenceKey(mk.Key), time.Now())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		// #nosec G703 -- ruta que da quien opera la CLI, no un usuario de la wiki
		os.Remove(out)
		if errors.Is(err, audit.ErrInvalidRange) {
			return errors.New("--from and --to must be dates (YYYY-MM-DD), from not after to")
		}
		return err
	}
	if pending, err := db.Pending(ctx); err == nil && len(pending) == 0 {
		audit.NewRecorder(store, time.Now, slog.New(slog.NewTextHandler(os.Stderr, nil))).Record(ctx, audit.Event{Action: audit.AuditExport,
			TargetType: "audit", TargetID: from + ".." + to, System: "cli", Meta: map[string]any{"format": "evidence", "events": rep.Events, "chain_ok": rep.ChainOK}})
	}
	fmt.Printf("evidence package: %s (%d events from %s to %s)\n", out, rep.Events, from, to)
	fmt.Printf("signing key id: %s (give it to the auditor through another channel)\n", rep.KeyID)
	if !rep.ChainOK {
		return fmt.Errorf("the package was written, but the audit chain is broken: %s", rep.ChainError)
	}
	return nil
}

// runAuditVerify recorre la cadena de la auditoría (SPEC §11.1). Abre la BD sin migrar: es
// una revisión, y tiene que poder correr sobre una copia restaurada sin tocarla.
func runAuditVerify(ctx context.Context, cfg config.Config) error {
	db, err := database.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer db.Close()
	rep, err := audit.Verify(ctx, repo.New(db))
	if err != nil {
		return err
	}
	if rep.Events == 0 {
		fmt.Println("audit chain ok: no events yet")
		return nil
	}
	fmt.Printf("audit chain ok: %d events (ids %d to %d)\n", rep.Events, rep.FirstID, rep.LastID)
	if rep.FirstID != 1 {
		fmt.Printf("events before %d were removed by the retention policy; the chain is anchored at %d\n", rep.FirstID, rep.FirstID)
	}
	return nil
}
