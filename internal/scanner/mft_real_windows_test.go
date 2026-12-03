package scanner

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"el-buscador/internal/mft"
)

// TestRealMFT levanta el árbol de un disco real leyendo su índice NTFS directo, y
// opcionalmente lo compara contra el recorrido normal. Solo corre con
// EL_BUSCADOR_REAL_MFT definido (p. ej. "C:"), y solo lee. Con
// EL_BUSCADOR_REAL_MFT_COMPARE, además recorre el disco y compara los totales.
func TestRealMFT(t *testing.T) {
	drive := os.Getenv("EL_BUSCADOR_REAL_MFT")
	if drive == "" {
		t.Skip("define EL_BUSCADOR_REAL_MFT con un disco, como C:")
	}
	if !mft.Available(drive) {
		t.Skipf("sin administrador o el disco no es NTFS: %s", drive)
	}

	started := time.Now()
	records, err := mft.Read(context.Background(), drive, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	readSeconds := time.Since(started).Seconds()
	var dirs, files, hardLinks, allocated int64
	for _, rec := range records {
		if rec.IsDir {
			dirs++
		} else {
			files++
			allocated += rec.Allocated
		}
		if rec.Names > 1 {
			hardLinks += int64(rec.Names - 1)
		}
	}
	const gib = 1024 * mib
	t.Logf("MFT: %d registros (%d carpetas, %d archivos, %d hard links), %.1f GB en disco, lectura en %.1f s",
		len(records), dirs, files, hardLinks, float64(allocated)/gib, readSeconds)

	result := Build(records, drive+`\`, nil, Options{})
	summary := result.Summary()
	t.Logf("árbol en %.1f s: %.1f GB, %d archivos, %d carpetas, %d hard links, %d enlaces, método %s",
		float64(summary.DurationMs)/1000, float64(summary.Size)/gib, summary.Files, summary.Dirs, summary.HardLinks, summary.Links, summary.Method)
	for _, file := range summary.TopFiles[:min(5, len(summary.TopFiles))] {
		t.Logf("archivo %8.2f GB  %s", float64(file.Size)/gib, file.Path)
	}

	// ¿En qué eslabón se rompe la cadena de una ruta perdida? Ejemplo conocido
	// de una corrida anterior, sin depender del recorrido.
	samples := []string{`C:\Users\kabir\iCloudPhotos\Photos\IMG_0677.MOV`}
	for _, path := range samples {
		for i := len(path); i > 0; {
			prefix := path[:i]
			_, ok := result.Find(prefix)
			t.Logf("ancestro %q: en el árbol = %v", prefix, ok)
			if i <= 3 {
				break
			}
			i = indexPrev(path, i)
		}
	}
	// El registro de cada carpeta sospechosa, tal como vino del MFT.
	shown := 0
	for _, rec := range records {
		if !rec.IsDir || shown >= 6 {
			continue
		}
		if rec.Name == "iCloudPhotos" || rec.Name == "Photos" {
			t.Logf("carpeta %s: frn=%x padre=%x attrs=%x tag=%x", rec.Name, rec.Frn, rec.ParentFrn, rec.Attrs, rec.Tag)
			shown++
		}
	}

	// La cadena de padres de un archivo del almacén de iCloud: ¿dónde se rompe?
	const mask = 0x0000FFFFFFFFFFFF
	byNumber := make(map[uint64]mft.Record)
	for _, rec := range records {
		byNumber[rec.Frn&mask] = rec
	}
	for _, start := range []uint64{0x5364, 0x3e08, 0xad24, 0x11f04, 0xa4055} {
		frn := start
		for depth := 0; depth < 8; depth++ {
			rec, ok := byNumber[frn]
			if !ok {
				dumped, found, err := mft.DumpRecord(drive, frn)
				if err != nil || !found {
					t.Logf("eslabón %x: no está en los records y el dump no lo da (err=%v found=%v)", frn, err, found)
				} else {
					t.Logf("eslabón %x: SOLO por dump: nombre=%q dir=%v attrs=%x tag=%x padre=%x", frn, dumped.Name, dumped.IsDir, dumped.Attrs, dumped.Tag, dumped.ParentFrn&mask)
				}
				break
			}
			t.Logf("eslabón %x: %q dir=%v attrs=%x tag=%x padre=%x", frn, rec.Name, rec.IsDir, rec.Attrs, rec.Tag, rec.ParentFrn&mask)
			if frn == rec.ParentFrn&mask {
				break
			}
			frn = rec.ParentFrn & mask
		}
	}
	// ¿Cuántos archivos dice el árbol que tiene esa carpeta?
	listing, err := result.Listing(`C:\Users\kabir\iCloudPhotos\Photos`)
	if err != nil {
		t.Logf("listing: %v", err)
	} else {
		t.Logf("Photos en el árbol: %d archivos en total, %d sin listar, %.1f GB en disco, %.1f GB en nube",
			listing.Files, listing.OtherFiles, float64(listing.Size)/gib, float64(listing.Cloud)/gib)
	}

	// Cruce directo: enumera la carpeta con la API normal y revisa qué números de
	// registro no están entre lo que la MFT entregó.
	known := make(map[uint64]bool)
	for _, rec := range records {
		known[rec.Frn&mask] = true
	}
	total, missing := 0, 0
	var missingIds []uint64
	var missingNames []string
	readDir(`C:\Users\kabir\iCloudPhotos\Photos`, func(e rawEntry) {
		total++
		if !known[uint64(e.id)&mask] {
			missing++
			if len(missingIds) < 4 {
				missingIds = append(missingIds, uint64(e.id))
				missingNames = append(missingNames, e.name)
			}
		}
	})
	t.Logf("Photos por enumeración: %d entradas, %d sin registro en la MFT leída; faltantes: %v con frn %x",
		total, missing, missingNames, missingIds)
	if len(missingIds) > 0 {
		dumped, found, err := mft.DumpRecord(drive, missingIds[0])
		if err != nil {
			t.Logf("dump: %v", err)
		} else {
			t.Logf("dump del registro %x: encontrado=%v frn=%x padre=%x nombre=%q attrs=%x tag=%x size=%d alloc=%d",
				missingIds[0], found, dumped.Frn, dumped.ParentFrn, dumped.Name, dumped.Attrs, dumped.Tag, dumped.Size, dumped.Allocated)
		}
	}

	// El registro crudo de uno de los "perdidos" por nombre: su $FILE_NAME dice si
	// el parser está leyendo otro nombre.
	var targetID uint64
	var targetName string
	readDir(`C:\Users\kabir\iCloudPhotos\Photos`, func(e rawEntry) {
		if targetID == 0 && strings.Contains(e.name, "ScreenRecording") {
			targetID, targetName = uint64(e.id), e.name
		}
	})
	if targetID != 0 {
		raw, err := mft.DumpRecordRaw(drive, targetID)
		if err != nil {
			t.Logf("dump raw: %v", err)
		} else if value, chars := fileNameAttrRaw(raw); chars == 0 {
			t.Logf("raw %x: sin $FILE_NAME", targetID)
		} else {
			t.Logf("raw %x (walk=%q): $FILE_NAME chars=%d ns=%d utf16=% x", targetID, targetName, value[0x40], value[0x41], value[0x42:min(0x42+chars*2, len(value))])
		}
	}

	if os.Getenv("EL_BUSCADOR_REAL_MFT_COMPARE") == "" {
		return
	}
	walkStart := time.Now()
	walked, err := ScanWith(context.Background(), drive+`\`, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	walkSummary := walked.Summary()
	t.Logf("recorrido en %.1f s: %.1f GB, %d archivos, %d carpetas",
		time.Since(walkStart).Seconds(), float64(walkSummary.Size)/gib, walkSummary.Files, walkSummary.Dirs)
	// La diferencia conocida: las vistas de iCloud materializan el contenido que
	// también vive en su almacén físico, y el recorrido lo ve en las dos rutas. El
	// árbol del MFT lo cuenta una vez, en la ruta física.
	if walkSummary.Size > summary.Size {
		t.Logf("diferencia a favor del recorrido: %.1f GB y %d archivos, vistas de nube contadas dos veces en el recorrido",
			float64(walkSummary.Size-summary.Size)/gib, walkSummary.Files-summary.Files)
	}
}

// indexPrev retrocede un segmento de ruta separado por \.
func indexPrev(path string, from int) int {
	for i := from - 2; i > 0; i-- {
		if path[i] == '\\' {
			return i + 1
		}
	}
	return 3 // la raíz "C:\"
}

// fileNameAttrRaw saca el $FILE_NAME residente de un registro crudo del MFT, con
// su longitud y namespace, sin pasar por el parser.
func fileNameAttrRaw(record []byte) ([]byte, int) {
	offset := int(uint16(record[0x14]) | uint16(record[0x15])<<8)
	for offset+16 <= len(record) {
		attrType := uint32(record[offset]) | uint32(record[offset+1])<<8 | uint32(record[offset+2])<<16 | uint32(record[offset+3])<<24
		if attrType == 0xFFFFFFFF {
			return nil, 0
		}
		attrLen := int(uint32(record[offset+4]) | uint32(record[offset+5])<<8 | uint32(record[offset+6])<<16 | uint32(record[offset+7])<<24)
		if attrLen < 16 || offset+attrLen > len(record) {
			return nil, 0
		}
		if attrType == 0x30 && record[offset+8] == 0 {
			valueOff := int(uint16(record[offset+0x14]) | uint16(record[offset+0x15])<<8)
			value := record[offset+valueOff:]
			chars := int(value[0x40])
			return value[:0x42+chars*2], chars
		}
		offset += attrLen
	}
	return nil, 0
}
