package auth

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/jpeg" // decodificadores de las fotos que se aceptan
	"image/png"
	"slices"

	"github.com/athomo001/kudawiki/internal/imaging"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Foto de perfil (SPEC §8.6.3): PNG cuadrado de 128 px. La misma conversión sirve para la foto
// que trae el directorio (attrs.photo): nunca se sirve lo que llegó de afuera.
const (
	MaxAvatarBytes = 5 << 20 // una foto de celular entra; igual se re-codifica a 128 px
	avatarSize     = 128
)

var (
	ErrAvatarTooLarge = errors.New("file_too_large")
	ErrAvatarType     = errors.New("unsupported_file_type")
)

// AvatarPNG recorta al centro el cuadrado más grande y lo lleva a 128 px. Solo PNG, JPEG o WebP:
// un SVG es un documento que podría ejecutar algo.
func AvatarPNG(ctx context.Context, data []byte) ([]byte, error) {
	if len(data) > MaxAvatarBytes {
		return nil, ErrAvatarTooLarge
	}
	dst := image.NewRGBA(image.Rect(0, 0, avatarSize, avatarSize))
	err := imaging.Decode(ctx, bytes.NewReader(data), func(img image.Image, format string) error {
		if !slices.Contains([]string{"png", "jpeg", "webp"}, format) {
			return ErrAvatarType
		}
		b := img.Bounds()
		side := min(b.Dx(), b.Dy())
		x, y := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, image.Rect(x, y, x+side, y+side), draw.Src, nil)
		return nil
	})
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, err
	}
	if err != nil {
		return nil, ErrAvatarType
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
