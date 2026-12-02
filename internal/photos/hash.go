package photos

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"

	xdraw "golang.org/x/image/draw"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// DiskDecoder decodifica imágenes del disco con la librería estándar. Los
// formatos de iPhone (HEIC) y los videos no están: se cuentan por fuera.
type DiskDecoder struct{}

// Hash decodifica una imagen y calcula su huella perceptual. El error errTooBig
// marca las imágenes que se saltan por su tamaño en píxeles.
func (DiskDecoder) Hash(path string) (Photo, error) {
	opened, err := os.Open(longPath(path))
	if err != nil {
		return Photo{}, err
	}
	config, _, err := image.DecodeConfig(opened)
	opened.Close()
	if err != nil {
		return Photo{}, fmt.Errorf("leer la imagen: %w", err)
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width*config.Height > maxPixels {
		return Photo{}, errTooBig
	}
	// Config solo lee el encabezado: la imagen completa se abre otra vez.
	file, err := os.Open(longPath(path))
	if err != nil {
		return Photo{}, err
	}
	defer file.Close()
	img, _, err := image.Decode(file)
	if err != nil {
		return Photo{}, fmt.Errorf("decodificar la imagen: %w", err)
	}
	return Photo{Path: path, Width: config.Width, Height: config.Height, Hash: dHash(img)}, nil
}

// dHash reduce la imagen a 9x8 en escala de grises y compara cada píxel con su
// vecino derecho: 64 bits que sobreviven a re-compresiones y cambios de tamaño.
func dHash(img image.Image) uint64 {
	const cols, rows = 9, 8
	small := image.NewGray(image.Rect(0, 0, cols, rows))
	xdraw.CatmullRom.Scale(small, small.Bounds(), img, img.Bounds(), xdraw.Src, nil)

	var hash uint64
	for y := range rows {
		for x := range cols - 1 {
			if small.GrayAt(x, y).Y < small.GrayAt(x+1, y).Y {
				hash |= 1 << (uint(y)*8 + uint(x))
			}
		}
	}
	return hash
}

// longPath evita el límite de 260 caracteres de Windows.
func longPath(path string) string {
	if strings.HasPrefix(path, `\\`) {
		return path
	}
	return `\\?\` + path
}
