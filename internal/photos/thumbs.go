package photos

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	xdraw "golang.org/x/image/draw"

	"el-buscador/internal/localfile"
)

// thumbCapBytes es el tope de la caché de miniaturas en disco.
const thumbCapBytes = 500 << 20

// Thumb devuelve la miniatura PNG de una foto, cabida en px×px. Sale de la
// caché de disco cuando ya existe: la llave es ruta + tamaño + fecha + tile,
// así que una foto que cambió se vuelve a decodificar.
func Thumb(file File, px int, dir string) ([]byte, error) {
	sum := sha256.Sum256([]byte(
		file.Path + "\x00" +
			strconv.FormatInt(file.Size, 10) + "\x00" +
			strconv.FormatInt(file.Modified, 10) + "\x00" +
			strconv.Itoa(px),
	))
	name := filepath.Join(dir, hex.EncodeToString(sum[:8])+".png")
	if cached, err := os.ReadFile(name); err == nil {
		return cached, nil
	}
	img, err := decodeForThumb(file.Path)
	if err != nil {
		return nil, err
	}
	thumb := scale(img, px)
	var buf bytes.Buffer
	if err := png.Encode(&buf, thumb); err != nil {
		return nil, err
	}
	// La caché es mejor esfuerzo: sin ella, la miniatura se vuelve a armar.
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(name, buf.Bytes(), 0o644)
	return buf.Bytes(), nil
}

// decodeForThumb decodifica con la misma guardia que el hash: se rechazan las
// imágenes enormes leyendo solo el encabezado, antes de gastar memoria.
func decodeForThumb(path string) (image.Image, error) {
	opened, err := localfile.Open(path)
	if err != nil {
		return nil, err
	}
	config, _, err := image.DecodeConfig(opened)
	opened.Close()
	if err != nil {
		return nil, fmt.Errorf("leer la imagen: %w", err)
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width*config.Height > maxPixels {
		return nil, errTooBig
	}
	file, err := localfile.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	img, _, err := image.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("decodificar la imagen: %w", err)
	}
	return img, nil
}

// scale reduce la imagen para que quepa en px×px, sin deformarla.
func scale(img image.Image, px int) image.Image {
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= px && height <= px {
		return img
	}
	target := image.NewRGBA(image.Rect(0, 0, fit(width, height, px), fit(height, width, px)))
	xdraw.ApproxBiLinear.Scale(target, target.Bounds(), img, bounds, xdraw.Src, nil)
	return target
}

// fit reduce un lado manteniendo la proporción; nunca baja de 1 px.
func fit(side, other, px int) int {
	if other <= px {
		return side
	}
	reduced := side * px / other
	if reduced < 1 {
		reduced = 1
	}
	return reduced
}

// TrimThumbs borra las miniaturas más viejas cuando la caché pasa del tope.
func TrimThumbs(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		name string
		size int64
		mod  time.Time
	}
	var items []item
	var total int64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		items = append(items, item{entry.Name(), info.Size(), info.ModTime()})
		total += info.Size()
	}
	if total <= thumbCapBytes {
		return
	}
	sort.Slice(items, func(a, b int) bool { return items[a].mod.Before(items[b].mod) })
	for _, it := range items {
		if total <= thumbCapBytes {
			break
		}
		if err := os.Remove(filepath.Join(dir, it.name)); err == nil {
			total -= it.size
		}
	}
}
