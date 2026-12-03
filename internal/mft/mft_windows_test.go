package mft

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"testing"
	"time"
	"unicode/utf16"
)

const filetimeSeconds1601 = 11_644_473_600

func filetimeOf(t time.Time) uint64 {
	return uint64(t.Unix()+filetimeSeconds1601) * 10_000_000
}

// makeRecord arma un registro de 1024 bytes como los escribe NTFS: encabezado,
// atributos y el arreglo de corrección con la secuencia al final de cada sector.
func makeRecord(index int64, seq uint16, inUse bool, baseRef uint64, attrs ...[]byte) []byte {
	buf := make([]byte, 1024)
	copy(buf, "FILE")
	binary.LittleEndian.PutUint16(buf[0x04:], 0x2A) // USA offset
	binary.LittleEndian.PutUint16(buf[0x06:], 3)    // USN + 2 sectores
	binary.LittleEndian.PutUint16(buf[0x10:], seq)
	var flags uint16
	if inUse {
		flags |= recordFlagInUse
	}
	binary.LittleEndian.PutUint16(buf[0x16:], flags)
	binary.LittleEndian.PutUint64(buf[0x20:], baseRef)
	binary.LittleEndian.PutUint16(buf[0x14:], 0x38) // primer atributo
	offset := 0x38
	for _, attr := range attrs {
		copy(buf[offset:], attr)
		offset += len(attr)
	}
	if offset+4 <= len(buf) {
		binary.LittleEndian.PutUint32(buf[offset:], attrEnd)
	}
	// El arreglo de corrección: los originales se guardan y va la secuencia.
	binary.LittleEndian.PutUint16(buf[0x2A:], seq)
	for i := 1; i <= 2; i++ {
		at := i*512 - 2
		binary.LittleEndian.PutUint16(buf[0x2A+i*2:], binary.LittleEndian.Uint16(buf[at:]))
		binary.LittleEndian.PutUint16(buf[at:], seq)
	}
	return buf
}

func residentAttr(attrType uint32, value []byte) []byte {
	length := (0x18 + len(value) + 7) &^ 7
	attr := make([]byte, length)
	binary.LittleEndian.PutUint32(attr[0x00:], attrType)
	binary.LittleEndian.PutUint32(attr[0x04:], uint32(length))
	binary.LittleEndian.PutUint32(attr[0x10:], uint32(len(value)))
	binary.LittleEndian.PutUint16(attr[0x14:], 0x18)
	copy(attr[0x18:], value)
	return attr
}

// dataAttr simula un $DATA no residente, con el espacio que ocupa y su tamaño.
func dataAttr(allocated, real uint64) []byte {
	attr := make([]byte, 0x48)
	binary.LittleEndian.PutUint32(attr[0x00:], attrData)
	binary.LittleEndian.PutUint32(attr[0x04:], 0x48)
	attr[0x08] = 1 // no residente
	binary.LittleEndian.PutUint16(attr[0x20:], 0x40)
	binary.LittleEndian.PutUint64(attr[0x28:], allocated)
	binary.LittleEndian.PutUint64(attr[0x30:], real)
	// Un run trivial; el parser no los lee, pero que parezca de verdad.
	attr[0x40] = 0x11
	attr[0x41] = 1
	return attr
}

func fileNameValue(parent uint64, name string, namespace byte) []byte {
	units := utf16.Encode([]rune(name))
	value := make([]byte, 0x42+len(units)*2)
	binary.LittleEndian.PutUint64(value[0x00:], parent)
	binary.LittleEndian.PutUint64(value[0x08:], filetimeOf(time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)))
	binary.LittleEndian.PutUint64(value[0x28:], 512)
	binary.LittleEndian.PutUint64(value[0x30:], 512)
	value[0x40] = byte(len(units))
	value[0x41] = namespace
	for i, unit := range units {
		binary.LittleEndian.PutUint16(value[0x42+i*2:], unit)
	}
	return value
}

func standardInfoValue(attrs uint32, modified time.Time) []byte {
	value := make([]byte, 0x30)
	binary.LittleEndian.PutUint64(value[0x08:], filetimeOf(modified))
	binary.LittleEndian.PutUint32(value[0x20:], attrs)
	return value
}

func reparseValue(tag uint32) []byte {
	value := make([]byte, 8)
	binary.LittleEndian.PutUint32(value, tag)
	return value
}

func indexRootValue() []byte { return make([]byte, 16) }

func TestParseFileRecord(t *testing.T) {
	const (
		index = 12345
		seq   = 7
	)
	modified := time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)
	attrs := [][]byte{
		residentAttr(attrStandardInformation, standardInfoValue(0x20, modified)),
		residentAttr(attrFileName, fileNameValue(5, "hola.txt", 1)),
		dataAttr(4096, 1000),
	}
	rec, inUse, isExtension, baseFrn, ok := parseRecord(makeRecord(index, seq, true, 0, attrs...), index)
	if !ok || !inUse || isExtension || baseFrn != 0 {
		t.Fatalf("ok=%v inUse=%v ext=%v base=%d", ok, inUse, isExtension, baseFrn)
	}
	if rec.Frn != uint64(index)|(uint64(seq)<<48) {
		t.Fatalf("frn = %d", rec.Frn)
	}
	if rec.ParentFrn != 5 {
		t.Fatalf("padre = %d", rec.ParentFrn)
	}
	if rec.Name != "hola.txt" || rec.Names != 1 || rec.IsDir {
		t.Fatalf("nombre: %+v", rec)
	}
	if rec.Size != 1000 || rec.Allocated != 4096 {
		t.Fatalf("tamaños: %d / %d", rec.Size, rec.Allocated)
	}
	if rec.Modified != int64(filetimeOf(modified)) {
		t.Fatalf("modificación: %d", rec.Modified)
	}
}

func TestParseDirectoryAndReparse(t *testing.T) {
	attrs := [][]byte{
		residentAttr(attrStandardInformation, standardInfoValue(0x10, time.Unix(0, 0))),
		residentAttr(attrFileName, fileNameValue(5, "carpeta", 3)),
		residentAttr(attrIndexRoot, indexRootValue()),
		residentAttr(attrReparsePoint, reparseValue(0x9000001C)),
	}
	rec, _, _, _, ok := parseRecord(makeRecord(42, 1, true, 0, attrs...), 42)
	if !ok || !rec.IsDir {
		t.Fatalf("no vio la carpeta: %+v", rec)
	}
	if rec.Tag != 0x9000001C {
		t.Fatalf("etiqueta = %x", rec.Tag)
	}
}

func TestParsePrefersLongNamesAndCountsLinks(t *testing.T) {
	attrs := [][]byte{
		residentAttr(attrFileName, fileNameValue(9, "HOLA~1.TXT", nameNamespaceDOS)),
		residentAttr(attrFileName, fileNameValue(9, "hola.txt", 1)),
		residentAttr(attrFileName, fileNameValue(8, "otro.txt", 1)),
	}
	rec, _, _, _, ok := parseRecord(makeRecord(77, 1, true, 0, attrs...), 77)
	if !ok {
		t.Fatal("no se pudo leer")
	}
	// El primer nombre largo gana; el alias corto queda de respaldo; el segundo
	// nombre largo es otro hard link.
	if rec.Name != "hola.txt" || rec.ParentFrn != 9 || rec.Names != 2 {
		t.Fatalf("%+v", rec)
	}

	// Solo alias corto: se usa el alias, porque así también se ve en el Explorador.
	attrs = [][]byte{residentAttr(attrFileName, fileNameValue(9, "CHICO.TXT", nameNamespaceDOS))}
	rec, _, _, _, ok = parseRecord(makeRecord(78, 1, true, 0, attrs...), 78)
	if !ok || rec.Name != "CHICO.TXT" || rec.ParentFrn != 9 {
		t.Fatalf("solo DOS: %+v", rec)
	}
}

func TestParseExtensionRecord(t *testing.T) {
	attrs := [][]byte{dataAttr(4096, 8192)}
	rec, _, isExtension, baseFrn, ok := parseRecord(makeRecord(999, 2, true, 321|(1<<48), attrs...), 999)
	if !ok || !isExtension {
		t.Fatalf("ok=%v ext=%v", ok, isExtension)
	}
	if baseFrn != 321|(1<<48) {
		t.Fatalf("base = %x", baseFrn)
	}
	if rec.Allocated != 4096 {
		t.Fatalf("espacio de extensión = %d", rec.Allocated)
	}
}

func TestParseSumsAlternateDataAndSkipsNamed(t *testing.T) {
	attrs := [][]byte{
		dataAttr(4096, 1024),
		dataAttr(8192, 2048),
		dataAttrNamed(512, 256, "mark.of.the.web"),
	}
	rec, _, _, _, ok := parseRecord(makeRecord(101, 1, true, 0, attrs...), 101)
	if !ok {
		t.Fatal("no se pudo leer")
	}
	// El stream sin nombre suma; el nombrado no cuenta porque el recorrido normal
	// tampoco lo ve.
	if rec.Allocated != 4096+8192 || rec.Size != 1024 {
		t.Fatalf("%+v", rec)
	}
}

func dataAttrNamed(allocated, real uint64, name string) []byte {
	units := utf16.Encode([]rune(name))
	attr := make([]byte, 0x40+2*len(units)+8)
	binary.LittleEndian.PutUint32(attr[0x00:], attrData)
	binary.LittleEndian.PutUint32(attr[0x04:], uint32(len(attr)))
	attr[0x08] = 1
	attr[0x09] = byte(len(units))
	binary.LittleEndian.PutUint16(attr[0x0A:], 0x40)
	binary.LittleEndian.PutUint16(attr[0x20:], uint16(0x40+2*len(units)))
	binary.LittleEndian.PutUint64(attr[0x28:], allocated)
	binary.LittleEndian.PutUint64(attr[0x30:], real)
	for i, unit := range units {
		binary.LittleEndian.PutUint16(attr[0x40+i*2:], unit)
	}
	return attr
}

func TestParseRejectsBrokenFixup(t *testing.T) {
	attrs := [][]byte{
		residentAttr(attrStandardInformation, standardInfoValue(0x20, time.Unix(0, 0))),
		residentAttr(attrFileName, fileNameValue(5, "hola.txt", 1)),
	}
	buf := makeRecord(200, 9, true, 0, attrs...)
	// Rompe la comprobación del segundo sector: el registro no se puede fiar.
	binary.LittleEndian.PutUint16(buf[512-2:], 0xBEEF)
	if _, _, _, _, ok := parseRecord(buf, 200); ok {
		t.Fatal("aceptó un registro con fixup roto")
	}

	// Magia equivocada.
	if _, _, _, _, ok := parseRecord([]byte("BAAD"+string(make([]byte, 1020))), 201); ok {
		t.Fatal("aceptó un registro BAAD")
	}
}

func TestParseNotInUse(t *testing.T) {
	attrs := [][]byte{residentAttr(attrFileName, fileNameValue(5, "libre.txt", 1))}
	rec, inUse, _, _, ok := parseRecord(makeRecord(300, 1, false, 0, attrs...), 300)
	if !ok || inUse {
		t.Fatalf("ok=%v inUse=%v", ok, inUse)
	}
	if rec.Name != "libre.txt" {
		t.Fatalf("nombre = %s", rec.Name)
	}
}

func TestMergeExtensionsAddsAllocatedToBase(t *testing.T) {
	records := []Record{
		{Frn: 321 | (1 << 48), ParentFrn: 5, Name: "fragmentado.bin", Size: 3 << 20, Allocated: 1 << 20},
	}
	mergeExtensions(records, []extension{
		{frn: 321 | (1 << 48), allocated: 2 << 20},
		{frn: 321 | (1 << 48), allocated: 512 << 10},
		{frn: 999, allocated: 4096}, // base que no está: se ignora
	})
	if records[0].Allocated != (1<<20)+(2<<20)+(512<<10) {
		t.Fatalf("asignado = %d", records[0].Allocated)
	}
	// El tamaño del contenido no cambia con las extensiones.
	if records[0].Size != 3<<20 {
		t.Fatalf("tamaño = %d", records[0].Size)
	}
}

func TestRealMFTDebug(t *testing.T) {
	drive := os.Getenv("EL_BUSCADOR_MFT_DEBUG")
	if drive == "" {
		t.Skip("define EL_BUSCADOR_MFT_DEBUG con un disco, como C:")
	}
	if !Available(drive) {
		t.Skip("sin administrador")
	}
	records, err := Read(context.Background(), drive, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var byAttrs, byIndex int64
	for _, rec := range records {
		if !rec.IsDir {
			continue
		}
		if rec.Attrs&fileAttrDirectoryOf != 0 {
			byAttrs++
		} else {
			byIndex++
		}
	}
	t.Logf("carpetas: %d con bit DIRECTORY, %d solo por $INDEX_ROOT", byAttrs, byIndex)

	// Histograma de etiquetas de reparse en carpetas: OneDrive, iCloud y demás
	// usan tags que hay que reconocer como nube.
	tags := make(map[uint32]int64)
	for _, rec := range records {
		if rec.IsDir && rec.Tag != 0 {
			tags[rec.Tag]++
		}
	}
	for tag, count := range tags {
		t.Logf("tag de carpeta %08x: %d", tag, count)
	}

	// ¿Quiénes son los huérfanos? Archivo o carpeta cuyo padre no está entre
	// las carpetas conocidas, enmascarando el número de secuencia como hace Build.
	const frnMask = 0x0000FFFFFFFFFFFF
	parents := make(map[uint64]bool)
	for _, rec := range records {
		if rec.IsDir {
			parents[rec.Frn&frnMask] = true
		}
	}
	missingDirs := make(map[uint64]int64)
	missingFiles := make(map[uint64]int64)
	var orphanDirs, orphanFiles int64
	var sample []string
	for _, rec := range records {
		parent := rec.ParentFrn & frnMask
		if parent == 5 || parents[parent] {
			continue
		}
		if rec.IsDir {
			orphanDirs++
			if len(sample) < 8 {
				sample = append(sample, fmt.Sprintf("%s (padre %x, %d hijos a la vista)", rec.Name, parent, missingDirs[parent]))
			}
			missingDirs[parent]++
			continue
		}
		orphanFiles++
		missingFiles[parent]++
	}
	t.Logf("huérfanos: %d carpetas y %d archivos, repartidos en %d padres faltantes; muestra de carpetas: %v", orphanDirs, orphanFiles, len(missingDirs), sample)
	// El padre que más huérfanos junta dice qué estructura es.
	var top uint64
	var topCount int64
	for parent, count := range missingFiles {
		if count > topCount {
			top, topCount = parent, count
		}
	}
	t.Logf("padre con más archivos huérfanos: %x con %d", top, topCount)

	// Junctions: ¿cuántos hijos citan a cada junction como padre?
	junctionChildren := make(map[uint64]int64)
	for _, rec := range records {
		if rec.IsDir {
			continue
		}
		junctionChildren[rec.ParentFrn&frnMask]++
	}
	names := make(map[uint64]string)
	var junctionTotal int64
	var junctionChildTotal int64
	for _, rec := range records {
		if rec.IsDir && rec.Tag == 0xA0000003 {
			names[rec.Frn&frnMask] = rec.Name
			junctionTotal++
		}
	}
	var topJunction uint64
	var topJunctionChildren int64
	for parent, count := range junctionChildren {
		if _, ok := names[parent]; ok {
			junctionChildTotal += count
			if count > topJunctionChildren {
				topJunction, topJunctionChildren = parent, count
			}
		}
	}
	t.Logf("junctions: %d, con %d archivos citándolos como padre; el más poblado: %q con %d",
		junctionTotal, junctionChildTotal, names[topJunction], topJunctionChildren)
}

const fileAttrDirectoryOf = 0x10

func TestMergeExtensionsCarriesReparseTag(t *testing.T) {
	records := []Record{
		// La carpeta desbordó su registro: el $REPARSE_POINT vive en una extensión.
		{Frn: 700, ParentFrn: 5, Name: "Photos", Attrs: 0x431},
	}
	mergeExtensions(records, []extension{
		{frn: 700, tag: 0x9000601A, hasTag: true},
		{frn: 700, allocated: 4096},
	})
	if records[0].Tag != 0x9000601A {
		t.Fatalf("etiqueta = %x", records[0].Tag)
	}
	if records[0].Allocated != 4096 {
		t.Fatalf("asignado = %d", records[0].Allocated)
	}

	// La etiqueta del registro base manda: la extensión no la pisa.
	records = []Record{{Frn: 701, ParentFrn: 5, Name: "otra", Tag: 0xA0000003}}
	mergeExtensions(records, []extension{{frn: 701, tag: 0x9000601A, hasTag: true}})
	if records[0].Tag != 0xA0000003 {
		t.Fatalf("etiqueta = %x", records[0].Tag)
	}
}

func TestMergeExtensionsCarriesName(t *testing.T) {
	// Un archivo grande mueve su $FILE_NAME a un registro de extensión cuando el
	// base desborda con su $DATA fragmentada.
	records := []Record{
		{Frn: 800, ParentFrn: 5, Size: 500 << 20, Allocated: 400 << 20},
	}
	mergeExtensions(records, []extension{
		{frn: 800, allocated: 100 << 20},
		{frn: 800, name: "ScreenRecording.mp4", parent: 900, names: 1, hasName: true},
	})
	rec := records[0]
	if rec.Name != "ScreenRecording.mp4" || rec.ParentFrn != 900 || rec.Names != 1 {
		t.Fatalf("%+v", rec)
	}

	// El nombre del base manda: la extensión no lo pisa.
	records = []Record{{Frn: 801, ParentFrn: 5, Name: "original.txt"}}
	mergeExtensions(records, []extension{{frn: 801, name: "otro.txt", parent: 5, names: 1, hasName: true}})
	if records[0].Name != "original.txt" || records[0].Names != 0 {
		t.Fatalf("%+v", records[0])
	}
}

func TestMergeExtensionsDoesNothingWhenEmpty(t *testing.T) {
	records := []Record{{Frn: 1, Allocated: 10}}
	mergeExtensions(records, nil)
	if records[0].Allocated != 10 {
		t.Fatalf("asignado = %d", records[0].Allocated)
	}
}

func encodeRun(length uint64, relative int64) []byte {
	lengthSize := 1
	switch {
	case length < 0x100:
		lengthSize = 1
	case length < 0x10000:
		lengthSize = 2
	default:
		lengthSize = 4
	}
	var out []byte
	abs := relative
	if abs < 0 {
		abs = -abs
	}
	// Con signo: los positivos necesitan el bit alto libre para no volverse
	// negativos al extender el signo.
	offsetSize := 1
	for {
		bits := uint(8 * offsetSize)
		if relative >= 0 && uint64(relative) < 1<<(bits-1) {
			break
		}
		if relative < 0 && uint64(abs) <= 1<<(bits-1) {
			break
		}
		offsetSize++
	}
	out = append(out, byte(lengthSize|offsetSize<<4))
	for i := 0; i < lengthSize; i++ {
		out = append(out, byte(length>>(8*i)))
	}
	value := uint64(relative)
	if relative < 0 {
		// Complemento a dos en los bytes que se escriben.
		value = 1<<(8*uint(offsetSize)) + uint64(relative)
	}
	for i := 0; i < offsetSize; i++ {
		out = append(out, byte(value>>(8*i)))
	}
	return out
}

func TestDecodeRuns(t *testing.T) {
	// Tres tramos: adelante, salto de hueco y hacia atrás.
	runs := []byte{}
	runs = append(runs, encodeRun(16, 1000)...)
	runs = append(runs, encodeRun(4, 20000)...)
	runs = append(runs, encodeRun(8, -5000)...)
	runs = append(runs, 0)
	got, err := decodeRuns(runs)
	if err != nil {
		t.Fatal(err)
	}
	want := []run{
		{startVcn: 0, clusters: 16, lcn: 1000},
		{startVcn: 16, clusters: 4, lcn: 21000},
		{startVcn: 20, clusters: 8, lcn: 16000},
	}
	if len(got) != len(want) {
		t.Fatalf("tramos = %+v", got)
	}
	for i, run := range want {
		if got[i] != run {
			t.Fatalf("tramo %d = %+v, quiero %+v", i, got[i], run)
		}
	}
	if coverage := runCoverage(got); coverage != 28 {
		t.Fatalf("cobertura = %d", coverage)
	}
	if needed := clustersNeeded(28*4096-1, 4096); needed != 28 {
		t.Fatalf("clusters necesarios = %d", needed)
	}

	// Extensiones rotas: se avisa en vez de colarse.
	if _, err := decodeRuns([]byte{0x0F, 1, 2, 3, 4}); err == nil {
		t.Fatal("aceptó una lista rota")
	}
}

func TestDataRunsFromRecord(t *testing.T) {
	// La propia $MFT se describe en el registro 0: un $DATA no residente con sus
	// extensiones de clusters.
	runs := []byte{}
	runs = append(runs, encodeRun(32, 50000)...)
	runs = append(runs, 0)
	attr := dataAttr(32*4096, 32*4096)
	copy(attr[0x40:], runs)
	attrs := [][]byte{residentAttr(attrStandardInformation, standardInfoValue(0x20, time.Unix(0, 0))), attr}
	record := makeRecord(0, 1, true, 0, attrs...)
	got, err := dataRuns(record)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].clusters != 32 || got[0].lcn != 50000 {
		t.Fatalf("%+v", got)
	}
}
