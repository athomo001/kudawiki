package imaging

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"testing"
)

func encode(t *testing.T, img image.Image) *bytes.Reader {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(b.Bytes())
}

// Un PNG de 16 bits de 5000×4000 comprime a poco, pero decodificado ocuparía ~153 MiB.
func TestDecodeRejectsByDecodedSize(t *testing.T) {
	big := encode(t, image.NewNRGBA64(image.Rect(0, 0, 5000, 4000)))
	called := false
	err := Decode(context.Background(), big, func(image.Image, string) error { called = true; return nil })
	if !errors.Is(err, ErrTooLarge) || called {
		t.Fatalf("err = %v, called = %v", err, called)
	}
	// La misma superficie en 8 bits (4 bytes por píxel, ~76 MiB) sí entra.
	ok := encode(t, image.NewNRGBA(image.Rect(0, 0, 5000, 4000)))
	if err := Decode(context.Background(), ok, func(img image.Image, f string) error {
		if f != "png" || img.Bounds().Dx() != 5000 {
			t.Errorf("format %q, bounds %v", f, img.Bounds())
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// Con el lugar ocupado, quien se va (ctx) no espera ni decodifica.
func TestDecodeWaitsForTheSlot(t *testing.T) {
	slot <- struct{}{}
	defer func() { <-slot }()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Decode(ctx, encode(t, image.NewGray(image.Rect(0, 0, 4, 4))), func(image.Image, string) error {
		t.Error("decoded without a slot")
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}
