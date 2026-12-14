// Package imaging decodifica las imágenes que suben las personas sin arriesgar la memoria del
// contenedor (SPEC §13.11: 512 MiB). Lo usan las miniaturas de la media (§4.4) y las fotos de
// perfil, también las que trae el directorio (§8.6.3).
package imaging

import (
	"context"
	"errors"
	"image"
	"image/color"
	"io"
)

// maxDecodedBytes es lo más que puede ocupar una imagen ya decodificada. Contar píxeles no
// alcanza: un PNG de 16 bits ocupa 8 bytes por píxel y comprime a casi nada (revisión KW-01).
const maxDecodedBytes = 128 << 20

// slot deja decodificar una imagen a la vez en todo el proceso: dos de 128 MiB juntas, más los
// cuatro Argon2id de 64 MiB (crypto.kdfSlots), ya no caben.
var slot = make(chan struct{}, 1)

var ErrTooLarge = errors.New("image too large to decode")

// Decode lee la imagen y se la pasa a use, que la usa mientras tiene el lugar. El formato es el
// nombre que registró su decodificador ("png", "jpeg"…).
func Decode(ctx context.Context, r io.ReadSeeker, use func(img image.Image, format string) error) error {
	cfg, _, err := image.DecodeConfig(r)
	if err != nil {
		return err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height)*bytesPerPixel(cfg.ColorModel) > maxDecodedBytes {
		return ErrTooLarge
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return err
	}
	select {
	case slot <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-slot }()
	img, format, err := image.Decode(r)
	if err != nil {
		return err
	}
	return use(img, format)
}

// bytesPerPixel es lo que ocupa cada píxel una vez decodificado. Ante la duda, lo más caro.
func bytesPerPixel(m color.Model) int64 {
	switch m {
	case color.GrayModel, color.AlphaModel:
		return 1
	case color.Gray16Model, color.Alpha16Model:
		return 2
	case color.YCbCrModel:
		return 3 // JPEG: 4:4:4 en el peor caso
	case color.RGBAModel, color.NRGBAModel, color.CMYKModel, color.NYCbCrAModel:
		return 4
	}
	if _, ok := m.(color.Palette); ok {
		return 1
	}
	return 8 // RGBA64, NRGBA64 y cualquier otro
}
