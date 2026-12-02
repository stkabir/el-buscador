package photos

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

// writePNG pinta un degradado con ruido: bordes que la huella percibe. Un
// relleno plano daría huella de ceros y haría "parecidas" a todas las planas.
func writePNG(t *testing.T, path string, width, height int, fill color.RGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	noise := rand.New(rand.NewSource(int64(fill.R) * int64(width)))
	for y := range height {
		for x := range width {
			noiseByte := byte(noise.Intn(16))
			// El degradado corre de izquierda a derecha, teñido con el relleno.
			wave := byte((x * 200) / width)
			img.SetRGBA(x, y, color.RGBA{fill.R + wave + noiseByte, fill.G + wave/2, fill.B + noiseByte, 255})
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
}

// writeJPEGSimilar codifica la misma imagen con otra calidad: parecida pero no
// idéntica byte a byte.
func writeJPEGSimilar(t *testing.T, source string, path string, quality int, scale int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(file)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	bounds := img.Bounds()
	if scale != 1 {
		small := image.NewRGBA(image.Rect(0, 0, bounds.Dx()/scale, bounds.Dy()/scale))
		for y := range small.Bounds().Dy() {
			for x := range small.Bounds().Dx() {
				r, g, b, _ := img.At(bounds.Min.X+x*scale, bounds.Min.Y+y*scale).RGBA()
				small.SetRGBA(x, y, color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255})
			}
		}
		img = small
	}
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if err := jpeg.Encode(out, img, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
}

// writePNGDifferent pinta un degradado vertical con otros tonos: una foto que
// no se parece a ninguna de las de degradado horizontal.
func writePNGDifferent(t *testing.T, path string, width, height int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	noise := rand.New(rand.NewSource(777))
	for y := range height {
		for x := range width {
			noiseByte := byte(noise.Intn(12))
			wave := byte((y * 200) / height)
			img.SetRGBA(x, y, color.RGBA{R: 10 + noiseByte, G: 40 + wave, B: 200 - wave/2, A: 255})
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
}

type countingDecoder struct {
	inner  Decoder
	decodes int64
}

func (c *countingDecoder) Hash(path string) (Photo, error) {
	c.decodes++
	return c.inner.Hash(path)
}

func TestFindGroupsSimilarPhotos(t *testing.T) {
	root := t.TempDir()
	writePNG(t, filepath.Join(root, "fotos", "original.png"), 200, 150, color.RGBA{R: 120, G: 60, B: 40, A: 255})
	source := filepath.Join(root, "fotos", "original.png")
	// La misma foto exportada con otra calidad y a la mitad: parecidas.
	writeJPEGSimilar(t, source, filepath.Join(root, "respaldo", "copia.jpg"), 60, 1)
	writeJPEGSimilar(t, source, filepath.Join(root, "otra", "chica.jpg"), 80, 2)
	// Una foto distinta: no debe meterse al grupo. Su degradado corre de arriba
	// hacia abajo, al revés que las demás.
	writePNGDifferent(t, filepath.Join(root, "otra", "distinta.png"), 200, 150)

	files := []File{
		{Path: filepath.Join(root, "fotos", "original.png"), Size: 200 << 10, Modified: 100},
		{Path: filepath.Join(root, "respaldo", "copia.jpg"), Size: 180 << 10, Modified: 100},
		{Path: filepath.Join(root, "otra", "chica.jpg"), Size: 120 << 10, Modified: 100},
		{Path: filepath.Join(root, "otra", "distinta.png"), Size: 200 << 10, Modified: 100},
		// En la nube: no se decodifica jamás.
		{Path: filepath.Join(root, "nube.jpg"), Size: 150 << 10, Modified: 100, CloudOnly: true},
		// Formato sin soporte: se cuenta por fuera.
		{Path: filepath.Join(root, "iphone.heic"), Size: 150 << 10, Modified: 100},
	}

	result := Find(context.Background(), files, DiskDecoder{}, nil, nil)
	if result.Hashed != 4 {
		t.Fatalf("huellas = %d, quiero 4", result.Hashed)
	}
	if result.SkippedCloud != 1 || result.SkippedFormat != 1 {
		t.Fatalf("saltos: %+v", result)
	}
	if len(result.Groups) != 1 {
		t.Fatalf("grupos = %d, quiero 1: %+v", len(result.Groups), result.Groups)
	}
	group := result.Groups[0]
	if len(group.Photos) != 3 {
		t.Fatalf("fotos en el grupo = %d, quiero 3", len(group.Photos))
	}
	// La más pesada va primero, como sugerencia de cuál conservar.
	if group.Photos[0].Path != files[0].Path {
		t.Fatalf("primera = %s", group.Photos[0].Path)
	}
}

func TestHashCacheAvoidsRedecoding(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "foto.png")
	writePNG(t, path, 150, 100, color.RGBA{R: 90, G: 90, B: 90, A: 255})
	file := File{Path: path, Size: 150 << 10, Modified: 42}

	cache := OpenCache(filepath.Join(t.TempDir(), "phashes.db"))
	defer cache.Close()

	counter := &countingDecoder{inner: DiskDecoder{}}
	if _, ok, err := hashCached(cache, counter, file); err != nil || !ok {
		t.Fatalf("primera: %v, %v", ok, err)
	}
	if counter.decodes != 1 {
		t.Fatalf("decodes = %d", counter.decodes)
	}
	// Misma ruta, tamaño y fecha: sale de la caché sin decodificar.
	if _, ok, err := hashCached(cache, counter, file); err != nil || !ok {
		t.Fatalf("segunda: %v, %v", ok, err)
	}
	if counter.decodes != 1 {
		t.Fatalf("la caché no evitó la decodificación: %d", counter.decodes)
	}

	// Cambia el tamaño o la fecha: la huella vieja no vale.
	changed := file
	changed.Modified = 43
	if _, ok, _ := hashCached(cache, counter, changed); !ok {
		t.Fatal("el archivo cambiado debía recalcularse")
	}
	if counter.decodes != 2 {
		t.Fatalf("decodes tras cambiar: %d", counter.decodes)
	}
}

func TestFindCountsUnreadableAndHuge(t *testing.T) {
	root := t.TempDir()
	writePNG(t, filepath.Join(root, "buena.png"), 100, 80, color.RGBA{R: 5, G: 5, B: 5, A: 255})
	broken := filepath.Join(root, "rota.jpg")
	if err := os.WriteFile(broken, []byte("no es una imagen"), 0o644); err != nil {
		t.Fatal(err)
	}

	result := Find(context.Background(), []File{
		{Path: filepath.Join(root, "buena.png"), Size: 150 << 10, Modified: 1},
		{Path: broken, Size: 150 << 10, Modified: 1},
	}, DiskDecoder{}, nil, nil)
	if result.Unreadable != 1 || result.Hashed != 1 {
		t.Fatalf("rota: %+v", result)
	}
	if len(result.Groups) != 0 {
		t.Fatalf("una sola foto no hace grupo: %+v", result.Groups)
	}

	// Demasiados píxeles: se salta con su propio contador.
	huge := filepath.Join(root, "enorme.png")
	writePNG(t, huge, 6000, 6000, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	result = Find(context.Background(), []File{
		{Path: huge, Size: 150 << 10, Modified: 1},
	}, DiskDecoder{}, nil, nil)
	if result.TooBig != 1 || result.Hashed != 0 {
		t.Fatalf("enorme: %+v", result)
	}
}

func TestVerifySimilarAcceptsAndRejects(t *testing.T) {
	root := t.TempDir()
	writePNG(t, filepath.Join(root, "a.png"), 160, 120, color.RGBA{R: 150, G: 30, B: 30, A: 255})
	a := filepath.Join(root, "a.png")
	writeJPEGSimilar(t, a, filepath.Join(root, "b.jpg"), 70, 1)
	writePNGDifferent(t, filepath.Join(root, "c.png"), 160, 120)

	if err := VerifySimilar(a, filepath.Join(root, "b.jpg")); err != nil {
		t.Fatalf("parecidas debían pasar: %v", err)
	}
	if err := VerifySimilar(a, filepath.Join(root, "c.png")); !errors.Is(err, errNoLongerSimilar) {
		t.Fatalf("distintas debían rechazarse: %v", err)
	}
}

func TestDistanceAndExtension(t *testing.T) {
	if d := distance(0x0000000000000000, 0x0000000000000003); d != 2 {
		t.Fatalf("distance = %d", d)
	}
	if d := distance(0xFFFFFFFFFFFFFFFF, 0x0000000000000000); d != 64 {
		t.Fatalf("distance = %d", d)
	}
	if ext := extension(`C:\fotos\IMG_0677.HEIC`); ext != "heic" {
		t.Fatalf("ext = %s", ext)
	}
	if ext := extension("sin-extension"); ext != "" {
		t.Fatalf("ext = %s", ext)
	}
	if !isPhoto(`C:\fotos\a.jpeg`) || isPhoto(`C:\fotos\a.docx`) {
		t.Fatal("isPhoto se equivoca")
	}
	if !isUnsupported(`C:\fotos\a.heic`) || isUnsupported(`C:\fotos\a.jpg`) {
		t.Fatal("isUnsupported se equivoca")
	}
}
