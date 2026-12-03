// Package mft lee la tabla maestra de archivos de NTFS (MFT) directamente. En vez
// de preguntarle al sistema carpeta por carpeta, lee el índice completo del volumen
// y de ahí sale el árbol. Requiere administrador y NTFS; si no está disponible, la
// app usa el recorrido normal. Solo lee: nunca abre archivos, así que ni siquiera
// toca los que están solo en la nube.
package mft

// Record es lo que importa de un registro del MFT. Frn es la referencia completa
// del archivo, con su número de secuencia, tal como la citan sus hijos.
type Record struct {
	Frn       uint64
	ParentFrn uint64
	Name      string
	Attrs     uint32
	// Tag es la etiqueta de reparse, si Attrs trae REPARSE_POINT. Distingue carpetas
	// de nube de junctions y symlinks.
	Tag uint32
	// Size es el tamaño del contenido y Allocated lo que ocupa en disco.
	Size      int64
	Allocated int64
	// Modified y Accessed son los FILETIME de la última modificación y del
	// último acceso. En muchos discos Windows deja de actualizar el acceso.
	Modified int64
	Accessed int64
	IsDir    bool
	// Names es cuántos nombres no-DOS tiene el registro: más de uno es hard link.
	Names int
}
