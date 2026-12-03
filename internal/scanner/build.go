package scanner

import (
	"container/heap"
	"slices"
	"time"

	"el-buscador/internal/mft"
)

// rootFrn es el número de registro del directorio raíz en cualquier volumen NTFS.
const rootFrn = 5

// frnMask saca el número de registro de una referencia completa: los bits altos
// traen el número de secuencia, que cambia cuando el registro se reutiliza. Los
// padres citan la secuencia vigente, así que para armar el árbol solo cuenta el
// número de registro.
const frnMask = 0x0000FFFFFFFFFFFF

// Build arma el árbol del disco a partir de los registros leídos de la MFT, con la
// misma forma que deja el recorrido normal: mismas rutas, mismas sumas, mismo
// avance y los mismos candidatos para duplicados. La raíz del árbol es root, como
// "C:\".
func Build(records []mft.Record, root string, tracker *Tracker, options Options) *Result {
	if tracker == nil {
		tracker = &Tracker{}
	}
	started := time.Now()

	byFrn := make(map[uint64]*node, len(records)/2+1)
	rootNode := &node{name: root}
	byFrn[rootFrn] = rootNode

	// Los padres pueden venir después que los hijos en la MFT: primero se crean
	// todos los nodos, luego se cuelgan.
	dirList := make([]dirRecord, 0, len(records)/8)
	fileList := make([]mft.Record, 0, len(records))
	var links int64
	for i := range records {
		rec := &records[i]
		kind := classify(rec.Attrs, rec.Tag)
		if kind == kindLink && rec.Tag == 0 {
			// Etiqueta perdida: el $REPARSE_POINT vive en un registro de extensión
			// que no se fusionó, o el registro quedó raro. Los junctions siempre
			// traen su etiqueta en el registro base, así que sin etiqueta no es un
			// junction; y sus hijos reales cuelgan del destino, no del enlace.
			// Se recorre: perderlo entero es peor que un conteo doble improbable.
			kind = kindDir
		}
		switch kind {
		case kindDir:
			n := &node{name: rec.Name}
			byFrn[rec.Frn&frnMask] = n
			dirList = append(dirList, dirRecord{node: n, rec: rec})
		case kindLink:
			// Junctions y symlinks: no se recorren, solo se cuentan, igual que el
			// recorrido normal.
			links++
		default:
			fileList = append(fileList, *rec)
		}
	}

	for _, item := range dirList {
		parent, ok := byFrn[item.rec.ParentFrn&frnMask]
		if !ok {
			// Huérfano: su padre se fue o es un enlace que no se recorre.
			continue
		}
		n := item.node
		n.parent = parent
		parent.children = append(parent.children, n)
	}

	// Solo cuenta lo que cuelga de la raíz. Una carpeta cuyo padre no está (como
	// los hijos de $Extend) arma un subárbol suelto: sus rutas serían relativas y
	// no deben llegar a duplicados ni al top. De paso, la herencia de
	// noCandidates va de arriba hacia abajo, sin depender del orden de la MFT.
	reachable := map[*node]bool{rootNode: true}
	tree := []*node{rootNode}
	for i := 0; i < len(tree); i++ {
		n := tree[i]
		for _, child := range n.children {
			child.noCandidates = n.noCandidates || (options.SkipCandidates != nil && options.SkipCandidates(child.name))
			reachable[child] = true
			tree = append(tree, child)
		}
	}

	var (
		candidates []Candidate
		hardLinks  int64
		top        fileHeap
		topFloor   int64
	)
	for i := range fileList {
		rec := &fileList[i]
		parent, ok := byFrn[rec.ParentFrn&frnMask]
		if !ok || !reachable[parent] {
			continue
		}
		size, cloud := measure(rec.Attrs, rec.Size, rec.Allocated)
		cloudOnly := rec.Attrs&cloudOnlyAttrs != 0
		parent.files = append(parent.files, fileEntry{
			name: rec.Name, size: size, cloud: cloud, cloudOnly: cloudOnly,
			modified: fileTimeToUnix(rec.Modified),
			accessed: fileTimeToUnix(rec.Accessed),
		})
		parent.ownFiles++
		parent.ownSize += size
		parent.ownCloud += cloud
		parent.ownLatest = max(parent.ownLatest, fileTimeToUnix(rec.Modified))
		if rec.Names > 1 {
			hardLinks += int64(rec.Names - 1)
		}
		if !parent.noCandidates && rec.Size >= MinCandidateSize && comparable(rec.Attrs, rec.Tag) {
			candidates = append(candidates, Candidate{
				dir: parent, name: rec.Name, Size: rec.Size, Allocated: rec.Allocated,
				Modified: rec.Modified, CloudOnly: cloudOnly,
			})
		}
		if size == 0 || size <= topFloor {
			continue
		}
		heap.Push(&top, Entry{Name: rec.Name, Path: parent.join(rec.Name), Size: size, Cloud: cloud, Files: 1})
		if len(top) > topFilesLimit {
			heap.Pop(&top)
		}
		if len(top) == topFilesLimit {
			topFloor = top[0].Size
		}
	}
	// La raíz también: tiene sus propios archivos.
	for _, n := range tree {
		slices.SortFunc(n.files, func(a, b fileEntry) int { return compareDesc(a.size+a.cloud, b.size+b.cloud) })
		if len(n.files) > dirFilesLimit {
			for _, file := range n.files[dirFilesLimit:] {
				n.otherFiles++
				n.otherSize += file.size
			}
		}
	}

	rootNode.sum()

	topDirs := make([]Entry, 0, topDirsLimit)
	var all []*node
	rootNode.collectTopDirs(&all)
	slices.SortFunc(all, func(a, b *node) int { return compareDesc(a.totalSize, b.totalSize) })
	for _, dir := range all[:min(len(all), topDirsLimit)] {
		topDirs = append(topDirs, dir.entry())
	}

	topFiles := make([]Entry, len(top))
	copy(topFiles, top)
	slices.SortFunc(topFiles, func(a, b Entry) int { return compareDesc(a.Size, b.Size) })

	dirs := int64(len(tree)) // incluye la raíz
	return &Result{
		root:       rootNode,
		candidates: candidates,
		summary: Summary{
			Root:       root,
			Size:       rootNode.totalSize,
			Cloud:      rootNode.totalCloud,
			Files:      rootNode.totalFiles,
			Dirs:       dirs,
			HardLinks:  hardLinks,
			Links:      links,
			Elevated:   true,
			DurationMs: time.Since(started).Milliseconds(),
			Method:     methodMft,
			TopFiles:   topFiles,
			TopDirs:    topDirs,
		},
	}
}

// dirRecord junta el nodo de una carpeta con su registro, para colgarlo cuando se
// sepa dónde va.
type dirRecord struct {
	node *node
	rec  *mft.Record
}
