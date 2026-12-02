package scanner

import (
	"fmt"
	"strings"
	"testing"

	"el-buscador/internal/mft"
)

const (
	fileAttrDirectory          = 0x10
	fileAttrOffline            = 0x1000
	fileAttrReparsePoint       = 0x400
	fileAttrRecallOnDataAccess = 0x400000
	reparseTagCloudFolder      = 0x9000701A
	reparseTagMountPoint       = 0xA0000003
)

// mftFile arma un registro de archivo listo para Build.
func mftFile(frn, parent uint64, name string, size int64, names, attrs uint32, modified int64) mft.Record {
	return mft.Record{Frn: frn, ParentFrn: parent, Name: name, Attrs: attrs, Size: size, Allocated: size, Modified: modified, Names: int(names)}
}

func mftDir(frn, parent uint64, name string, tag uint32) mft.Record {
	return mft.Record{Frn: frn, ParentFrn: parent, Name: name, Attrs: fileAttrDirectory | attrsFor(tag), Tag: tag, IsDir: true}
}

// attrsFor arma los atributos de una carpeta, con reparse si trae etiqueta.
func attrsFor(tag uint32) uint32 {
	if tag != 0 {
		return fileAttrReparsePoint
	}
	return 0
}

func buildFrom(t *testing.T, records []mft.Record, skip func(string) bool) *Result {
	t.Helper()
	return Build(records, `C:\`, nil, Options{SkipCandidates: skip})
}

func TestBuildMatchesWalkShape(t *testing.T) {
	records := []mft.Record{
		// Raíz: un archivo grande, una carpeta con dos, y un nodo_modules.
		mftFile(10, rootFrn, "grande.bin", 3*mib, 1, 0x20, 100),
		mftDir(11, rootFrn, "proyecto", 0),
		mftDir(12, 11, "node_modules", 0),
		mftDir(13, 12, "paquete", 0),
		mftFile(14, 13, "deps.bin", 2*mib, 1, 0x20, 200),
		mftFile(15, 11, "codigo.js", 1024, 1, 0x20, 300),
	}
	result := buildFrom(t, records, func(name string) bool { return name == "node_modules" })
	summary := result.Summary()
	if summary.Method != methodMft || !summary.Elevated {
		t.Fatalf("método = %q, admin = %v", summary.Method, summary.Elevated)
	}
	if summary.Size != 5*mib+1024 {
		t.Fatalf("tamaño = %d", summary.Size)
	}
	// Carpetas: raíz, proyecto, node_modules y paquete.
	if summary.Dirs != 4 {
		t.Fatalf("carpetas = %d", summary.Dirs)
	}
	if summary.Files != 3 {
		t.Fatalf("archivos = %d", summary.Files)
	}

	// El árbol navega igual que el del recorrido.
	listing, err := result.Listing(`C:\proyecto`)
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Dirs) != 1 || listing.Dirs[0].Name != "node_modules" {
		t.Fatalf("carpetas de proyecto: %+v", listing.Dirs)
	}
	if len(listing.FileItems) != 1 || listing.FileItems[0].Name != "codigo.js" {
		t.Fatalf("archivos de proyecto: %+v", listing.FileItems)
	}
	if entry, ok := result.Find(`C:\proyecto\node_modules\paquete\deps.bin`); !ok || entry.Size != 2*mib {
		t.Fatalf("find: %+v, %v", entry, ok)
	}

	// La búsqueda por nombre también sirve sobre el árbol del MFT.
	match := result.SearchName(NameFilter{Query: "grande"})
	if match.Total != 1 || match.Results[0].Name != "grande.bin" {
		t.Fatalf("búsqueda: %+v", match)
	}

	// Los candidatos respetan node_modules: solo grande.bin es comparable.
	if got := len(result.Candidates()); got != 1 {
		t.Fatalf("candidatos = %d, quiero 1", got)
	}
	// Top de archivos: el más grande primero, y todos los que pesan.
	if len(summary.TopFiles) != 3 || summary.TopFiles[0].Name != "grande.bin" {
		t.Fatalf("top: %+v", summary.TopFiles)
	}
}

func TestBuildSkipsLinksAndOrphans(t *testing.T) {
	records := []mft.Record{
		mftFile(10, rootFrn, "datos.bin", mib, 1, 0x20, 0),
		// Junction a otra parte: se cuenta como enlace, no se recorre.
		mftDir(11, rootFrn, "afuera", reparseTagMountPoint),
		// Los registros dentro del junction no existen en la MFT, pero por si algo
		// apuntara ahí, se cae como huérfano.
		mftFile(12, 11, "de-enlace.bin", mib, 1, 0x20, 0),
		// Huérfano de verdad: su padre no está.
		mftFile(13, 999, "huerfano.bin", mib, 1, 0x20, 0),
		// Enlace a archivo.
		mftDir(14, rootFrn, "enlace-dir", reparseTagMountPoint),
	}
	result := buildFrom(t, records, nil)
	summary := result.Summary()
	if summary.Size != mib {
		t.Fatalf("tamaño = %d, los huérfanos y enlaces no suman", summary.Size)
	}
	if summary.Links != 2 {
		t.Fatalf("enlaces = %d, quiero 2", summary.Links)
	}
	if summary.Files != 1 {
		t.Fatalf("archivos = %d", summary.Files)
	}
}

func TestBuildTraversesCloudFolders(t *testing.T) {
	records := []mft.Record{
		mftDir(11, rootFrn, "iCloudDrive", reparseTagCloudFolder),
		// Placeholder: el contenido no está en el disco, solo en la nube.
		{Frn: 12, ParentFrn: 11, Name: "en-nube.txt", Attrs: fileAttrRecallOnDataAccess | fileAttrOffline | fileAttrReparsePoint, Size: 4096, Allocated: 0, Names: 1},
		mftFile(13, rootFrn, "local.txt", 8192, 1, 0x20, 0),
	}
	result := buildFrom(t, records, nil)
	summary := result.Summary()
	// La carpeta de nube sí se recorre: en el disco ocupa lo local (8 KB).
	if summary.Size != 8192 {
		t.Fatalf("tamaño = %d", summary.Size)
	}
	// El placeholder cuenta con su parte en la nube.
	listing, err := result.Listing(`C:\iCloudDrive`)
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.FileItems) != 1 || listing.FileItems[0].Cloud != 4096 {
		t.Fatalf("nube: %+v", listing.FileItems)
	}
	if summary.Cloud != 4096 {
		t.Fatalf("nube total = %d", summary.Cloud)
	}
}

func TestBuildKeepsFoldersWithLostReparseTag(t *testing.T) {
	// Una carpeta de nube cuyo $REPARSE_POINT quedó en un registro de extensión:
	// el atributo está, la etiqueta no. Se recorre en vez de perder todo lo que
	// hay dentro.
	records := []mft.Record{
		{Frn: 11, ParentFrn: rootFrn, Name: "Photos", Attrs: fileAttrDirectory | fileAttrReparsePoint | 0x20, Tag: 0},
		{Frn: 12, ParentFrn: 11, Name: "IMG_0677.MOV", Attrs: 0x20, Size: 4096, Allocated: 4096, Names: 1},
	}
	result := buildFrom(t, records, nil)
	summary := result.Summary()
	if summary.Links != 0 {
		t.Fatalf("enlaces = %d, la carpeta sin etiqueta no es un enlace", summary.Links)
	}
	listing, err := result.Listing(`C:\Photos`)
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.FileItems) != 1 || listing.FileItems[0].Name != "IMG_0677.MOV" {
		t.Fatalf("contenido: %+v", listing.FileItems)
	}

	// Con etiqueta de junction sí es un enlace, como siempre.
	records = append(records, mftDir(13, rootFrn, "afuera", reparseTagMountPoint))
	result = buildFrom(t, records, nil)
	if result.Summary().Links != 1 {
		t.Fatalf("enlaces = %d, el junction debía contarse", result.Summary().Links)
	}
}

func TestBuildCountsHardLinksOnce(t *testing.T) {
	records := []mft.Record{
		// Un registro con dos nombres: el mismo archivo visto por dos rutas.
		mftFile(10, rootFrn, "original.bin", 4*mib, 2, 0x20, 0),
		mftFile(11, rootFrn, "normal.bin", mib, 1, 0x20, 0),
	}
	result := buildFrom(t, records, nil)
	summary := result.Summary()
	if summary.Size != 5*mib {
		t.Fatalf("tamaño = %d, el hard link se contó de más", summary.Size)
	}
	if summary.HardLinks != 1 {
		t.Fatalf("hard links = %d", summary.HardLinks)
	}
	if summary.Files != 2 {
		t.Fatalf("archivos = %d", summary.Files)
	}
}

func TestBuildIgnoresExtensionLikeRecords(t *testing.T) {
	// Los registros de extensión se fusionan en mft.Read, no en Build. Aquí uno
	// que se cuela igual no debe romper el árbol ni sumar espacio.
	records := []mft.Record{
		mftFile(10, rootFrn, "solo.bin", mib, 1, 0x20, 0),
		{Frn: 1001, ParentFrn: 0, Name: "$E10", Attrs: 0, Size: 0, Allocated: mib},
	}
	result := buildFrom(t, records, nil)
	if result.Summary().Size != mib {
		t.Fatalf("tamaño = %d", result.Summary().Size)
	}
}

func TestBuildLastActivityAndSearch(t *testing.T) {
	// Los tiempos del MFT son FILETIME: 100 ns desde 1601.
	filetime := func(unixSeconds int64) int64 {
		return (unixSeconds + 11_644_473_600) * 10_000_000
	}
	records := []mft.Record{
		mftFile(10, rootFrn, "foto-2023.jpg", 2*mib, 1, 0x20, filetime(1700000000)),
		mftFile(11, rootFrn, "factura.txt", 1024, 1, 0x20, filetime(1700000500)),
	}
	result := buildFrom(t, records, nil)
	// La última actividad sale de los tiempos del MFT.
	if got := result.LastActivity(`C:\`, func(string) bool { return false }); got != 1700000500 {
		t.Fatalf("actividad = %d", got)
	}
	match := result.SearchName(NameFilter{Exts: []string{"jpg"}})
	if match.Total != 1 || !strings.HasSuffix(match.Results[0].Path, "foto-2023.jpg") {
		t.Fatalf("búsqueda: %+v", match)
	}
}

func TestBuildListingSummarizesBeyondTwenty(t *testing.T) {
	records := []mft.Record{
		mftDir(11, rootFrn, "muchos", 0),
	}
	for i := range dirFilesLimit + 5 {
		records = append(records, mftFile(uint64(100+i), 11, fmt.Sprintf("%02d.bin", i), int64(1024*(i+1)), 1, 0x20, 0))
	}
	result := buildFrom(t, records, nil)
	listing, err := result.Listing(`C:\muchos`)
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.FileItems) != dirFilesLimit || listing.OtherFiles != 5 {
		t.Fatalf("listado: %d archivos, %d otros", len(listing.FileItems), listing.OtherFiles)
	}
	// Los otros son los 5 más chicos (1 a 5 KB), tras ordenar de mayor a menor.
	if listing.OtherSize != int64(1024*sumFrom(1, 5)) {
		t.Fatalf("otros bytes = %d", listing.OtherSize)
	}
}

func sumFrom(from, to int) int {
	total := 0
	for i := from; i <= to; i++ {
		total += i
	}
	return total
}

// Un subárbol cuyo padre no está (como los hijos de $Extend) no debe llegar a
// candidatos ni al top con rutas relativas.
func TestBuildDropsDetachedSubtrees(t *testing.T) {
	big := int64(MinCandidateSize * 4)
	result := buildFrom(t, []mft.Record{
		mftDir(100, 11, "$RmMetadata", 0),
		mftDir(101, 100, "$TxfLog", 0),
		mftFile(102, 101, "log.blf", big, 1, 0, 0),
		mftFile(103, 101, "copy.blf", big, 1, 0, 0),
	}, nil)
	if got := len(result.Candidates()); got != 0 {
		t.Fatalf("candidatos de un subárbol suelto: %d", got)
	}
	summary := result.Summary()
	if len(summary.TopFiles) != 0 || summary.Dirs != 1 || summary.Files != 0 {
		t.Fatalf("el subárbol suelto se coló: top=%v dirs=%d files=%d", summary.TopFiles, summary.Dirs, summary.Files)
	}
}

// La herencia de noCandidates no depende del orden: el hijo puede venir antes
// que su padre en la MFT.
func TestBuildInheritsSkipRegardlessOfOrder(t *testing.T) {
	result := buildFrom(t, []mft.Record{
		mftDir(201, 200, "pkg", 0),
		mftFile(202, 201, "big.bin", MinCandidateSize*2, 1, 0, 0),
		mftDir(200, 5, "node_modules", 0),
	}, func(name string) bool { return name == "node_modules" })
	if got := len(result.Candidates()); got != 0 {
		t.Fatalf("candidatos dentro de node_modules: %d", got)
	}
}

// La raíz también ordena sus archivos y resume los que pasan del límite.
func TestBuildRootListingIsSorted(t *testing.T) {
	var records []mft.Record
	for i := 1; i <= 25; i++ {
		records = append(records, mftFile(uint64(100+i), 5, fmt.Sprintf("f%02d", i), int64(i)*4096, 1, 0, 0))
	}
	listing, err := buildFrom(t, records, nil).Listing(`C:\`)
	if err != nil {
		t.Fatal(err)
	}
	if listing.FileItems[0].Name != "f25" || listing.OtherFiles != 5 {
		t.Fatalf("raíz sin ordenar: primero=%s otros=%d", listing.FileItems[0].Name, listing.OtherFiles)
	}
}

// El mapa no cuenta dos veces lo que ya va resumido en Other.
func TestBuildTreeDoesNotDoubleCount(t *testing.T) {
	records := []mft.Record{mftDir(100, 5, "d", 0)}
	for i := 0; i < 25; i++ {
		records = append(records, mftFile(uint64(200+i), 100, fmt.Sprintf("f%02d", i), 4096, 1, 0, 0))
	}
	result := buildFrom(t, records, nil)
	tree, _, err := result.Tree(`C:\d`, 1)
	if err != nil {
		t.Fatal(err)
	}
	total := tree.Other
	for _, child := range tree.Children {
		total += child.Size
	}
	if total != tree.Size {
		t.Fatalf("el mapa suma %d y la carpeta pesa %d", total, tree.Size)
	}
}
