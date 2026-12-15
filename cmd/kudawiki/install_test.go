package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/athomo001/kudawiki/internal/config"
	"github.com/athomo001/kudawiki/internal/crypto"
)

// Cada pérdida dice qué falta y qué hacer; nunca se arranca con una base vacía ni se manda a correr
// init sobre una base que perdió su llave.
func TestCheckInstalled(t *testing.T) {
	for _, c := range []struct {
		name    string
		key, db bool
		want    string
	}{
		{"nothing", false, false, "there is no wiki here"},
		{"key lost", false, true, "put your copy of master.key back"},
		{"database lost", true, false, "kudawiki restore"},
		{"complete", true, true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := installConfig(t)
			if c.key {
				if err := crypto.GenerateMasterKey(cfg.MasterKeyFile); err != nil {
					t.Fatal(err)
				}
			}
			if c.db {
				if err := os.MkdirAll(filepath.Dir(cfg.DBPath()), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(cfg.DBPath(), []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			err := checkInstalled(cfg)
			if c.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}
}

// init sobre una base sin llave no crea otra; uno que falla no deja nada y se puede repetir.
func TestInitNeverRekeysADatabase(t *testing.T) {
	cfg := installConfig(t)
	stdin := os.Stdin
	t.Cleanup(func() { os.Stdin = stdin })
	run := func(password string) error {
		file := filepath.Join(t.TempDir(), "stdin")
		if err := os.WriteFile(file, []byte(password+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		os.Stdin = f
		return runInit(context.Background(), cfg, "admin@example.com", "Admin")
	}
	if err := run("x"); err == nil {
		t.Fatal("a one letter password was accepted")
	}
	if err := run("una-clave-larga-de-prueba"); err != nil {
		t.Fatalf("init after a failed one: %v", err)
	}
	if err := checkInstalled(cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(cfg.MasterKeyFile, cfg.MasterKeyFile+".lost"); err != nil {
		t.Fatal(err)
	}
	if err := run("una-clave-larga-de-prueba"); err == nil || !strings.Contains(err.Error(), "already a database") {
		t.Errorf("err = %v", err)
	}
	if exists(cfg.MasterKeyFile) {
		t.Error("init wrote a new key next to an existing database")
	}
}

func installConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := config.Config{DataDir: t.TempDir(), MasterKeyFile: filepath.Join(t.TempDir(), "master.key")}
	cfg.Backup.KeyFile = filepath.Join(t.TempDir(), "backup.key")
	return cfg
}
