package main

// Salud: `kudawiki healthcheck`, `doctor` y `search rebuild` (§13.7, §9).

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/athomo001/kudawiki/internal/backup"
	"github.com/athomo001/kudawiki/internal/config"
	"github.com/athomo001/kudawiki/internal/database"
	"github.com/athomo001/kudawiki/internal/health"
	"github.com/athomo001/kudawiki/internal/repo"
	"github.com/athomo001/kudawiki/internal/wiki"
)

// runHealthcheck existe porque la imagen distroless no tiene shell ni curl (SPEC §13.11).
func runHealthcheck(cfg config.Config) error {
	_, port, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 3 * time.Second}
	scheme := "http"
	if cfg.TLS.CertFile != "" {
		// Con TLS propio el certificado es del nombre público, no de 127.0.0.1: no se puede
		// verificar contra la dirección local, y aquí solo se pregunta si el proceso responde.
		scheme = "https"
		// #nosec G402 -- healthcheck contra el propio servidor en localhost: el certificado es del nombre público
		client.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}} //nolint:gosec // solo /healthz en 127.0.0.1
	}
	resp, err := client.Get(scheme + "://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz returned %d", resp.StatusCode)
	}
	return nil
}

// runSearchRebuild regenera el índice de búsqueda (SPEC §9.7).
func runSearchRebuild(ctx context.Context, cfg config.Config) error {
	if len(os.Args) < 3 || os.Args[2] != "rebuild" {
		return errors.New(`usage: kudawiki search rebuild`)
	}
	db, err := database.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		return err
	}
	return repo.New(db).RebuildIndex(ctx, wiki.IndexDoc)
}

// runDoctor revisa la salud del contenido (SPEC §13.7), con el SHA-256 de cada archivo. Con
// --fix aplica los dos arreglos automáticos: reconstruir el índice y borrar los archivos que no
// tienen fila. Para eso el servidor tiene que estar detenido: un archivo recién subido, antes
// de que se guarde su fila, parecería sobrante.
func runDoctor(ctx context.Context, cfg config.Config, wsSlug string, fix bool) error {
	if fix {
		if used, err := backup.InUse(cfg.DBPath()); err != nil {
			return err
		} else if used {
			return errors.New("--fix needs the server stopped; without --fix, doctor only reads and can run anytime")
		}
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
	areas, err := store.ListWorkspaces(ctx)
	if err != nil {
		return err
	}
	if wsSlug != "" {
		areas = slices.DeleteFunc(areas, func(w repo.Workspace) bool { return w.Slug != wsSlug })
		if len(areas) == 0 {
			return fmt.Errorf("no area %q", wsSlug)
		}
	}
	opts := health.Options{StorageDir: cfg.StorageDir(), Areas: areas, Global: wsSlug == "", Hash: true, Now: time.Now(), RemindAfter: cfg.RemindAfter()}
	problems, err := health.Check(ctx, store, opts)
	if err != nil {
		return err
	}
	if wsSlug == "" {
		_, ps, err := health.BackupChecks(ctx, store, time.Now())
		if err != nil {
			return err
		}
		problems = append(ps, problems...)
	}
	if fix && len(problems) > 0 {
		if err := doctorFix(ctx, store, cfg, areas, problems); err != nil {
			return err
		}
		if problems, err = health.Check(ctx, store, opts); err != nil {
			return err
		}
	}
	errs := 0
	for _, p := range problems {
		if p.Severity == health.Error {
			errs++
		}
		fmt.Printf("%-7s  %-26s  %-12s  %s  %s\n", p.Severity, p.Check, p.Area, p.Page, p.Detail)
	}
	fmt.Printf("%d areas checked: %d errors, %d warnings\n", len(areas), errs, len(problems)-errs)
	if errs > 0 {
		return errors.New("the content has errors")
	}
	return nil
}

// doctorFix aplica los arreglos automáticos de §13.7 y deja lo demás para una persona.
func doctorFix(ctx context.Context, store *repo.Repo, cfg config.Config, areas []repo.Workspace, problems []health.Problem) error {
	wsID := make(map[string]string, len(areas))
	for _, w := range areas {
		wsID[w.Slug] = w.ID
	}
	reindex := false
	for _, p := range problems {
		switch {
		case strings.HasPrefix(p.Check, "search."):
			reindex = true
		case p.Check == "media.stray_file":
			// #nosec G703 -- p.Detail es un nombre de archivo que listó health.Check dentro de storage/, no entrada de un usuario
			if err := os.Remove(filepath.Join(cfg.StorageDir(), "ws_"+wsID[p.Area], p.Detail)); err != nil {
				return err
			}
			fmt.Println("fixed: removed stray file", p.Area, p.Detail)
		}
	}
	if reindex {
		if err := store.RebuildIndex(ctx, wiki.IndexDoc); err != nil {
			return err
		}
		fmt.Println("fixed: search index rebuilt")
	}
	return nil
}
