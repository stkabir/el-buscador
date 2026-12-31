package paths

// El disco de una Mac no distingue mayúsculas, salvo que se formatee para eso. Tratar
// "A" y "a" como el mismo archivo es lo cauto: en ese caso raro la app se niega.
const foldsCase = true

// toolFolders son relativas a la carpeta del usuario, salvo las que empiezan con "/".
var toolFolders = []string{
	"/opt/homebrew/bin", "/usr/local/bin", "/usr/local/go/bin",
	".local/bin", "Library/pnpm", ".cargo/bin", ".volta/bin", ".bun/bin", "go/bin",
}
