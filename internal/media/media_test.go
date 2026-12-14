package media

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		`informe final.pdf`:   "informe final.pdf",
		`../../etc/passwd`:    "passwd",
		`C:\Users\x\foto.png`: "foto.png",
		"a\"b\x00c\n.txt":     "abc.txt",
		"":                    "archivo",
	} {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Una imagen que decodificada no cabe queda sin miniatura (revisión KW-01): el original se guarda
// igual en Upload, porque thumbnail solo devuelve un error.
func TestThumbnailSkipsHugeImages(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, img image.Image) string {
		p := filepath.Join(dir, name)
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		return p
	}
	s := &Service{}
	ctx := context.Background()

	big := write("big", image.NewNRGBA64(image.Rect(0, 0, 5000, 4000))) // ~153 MiB decodificada
	if err := s.thumbnail(ctx, big, big+".thumb"); err == nil {
		t.Fatal("16-bit 20 MP image got a thumbnail")
	}
	if _, err := os.Stat(big + ".thumb"); !os.IsNotExist(err) {
		t.Errorf("thumbnail file left behind: %v", err)
	}

	small := write("small", image.NewNRGBA(image.Rect(0, 0, 640, 480)))
	if err := s.thumbnail(ctx, small, small+".thumb"); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(small + ".thumb")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if cfg, err := png.DecodeConfig(f); err != nil || cfg.Width != thumbMax {
		t.Errorf("thumbnail = %+v, %v", cfg, err)
	}
}
