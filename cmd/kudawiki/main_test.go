package main

import (
	"bytes"
	"context"
	"flag"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
)

// Los flags se leen antes o después del subcomando; los que no son de este FlagSet quedan para
// el subcomando.
func TestParseInterleaved(t *testing.T) {
	fs := flag.NewFlagSet("x", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "")
	from := fs.String("from", "", "")
	to := fs.String("to", "", "")
	got := parseInterleaved(fs, []string{"export", "--from", "2026-01-01", "--to=2026-02-01", "--dry-run", "split", "--shares", "3", "--all"})
	if !*dry || *from != "2026-01-01" || *to != "2026-02-01" {
		t.Errorf("flags: dry=%v from=%q to=%q", *dry, *from, *to)
	}
	if want := []string{"export", "split", "--shares", "3", "--all"}; !slices.Equal(got, want) {
		t.Errorf("positional = %q, want %q", got, want)
	}
}

// Un job que entra en pánico no tumba la wiki: queda en el log y vuelve a arrancar (revisión KW-04).
func TestSuperviseRestartsAfterPanic(t *testing.T) {
	restartPause = time.Millisecond
	t.Cleanup(func() { restartPause = time.Minute })
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, nil))
	runs := 0
	supervise(context.Background(), log, "demo", func(context.Context) {
		runs++
		if runs == 1 {
			panic("datos inesperados")
		}
	})
	if runs != 2 {
		t.Errorf("runs = %d, want 2 (one panic, one normal run)", runs)
	}
	if !strings.Contains(out.String(), `"msg":"job panic"`) || !strings.Contains(out.String(), `"job":"demo"`) {
		t.Errorf("log = %s", out.String())
	}
}
