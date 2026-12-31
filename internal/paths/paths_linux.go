package paths

const foldsCase = false

// toolFolders son relativas a la carpeta del usuario, salvo las que empiezan con "/".
var toolFolders = []string{
	"/usr/local/bin", "/usr/local/go/bin", "/snap/bin",
	".local/bin", ".local/share/pnpm", ".cargo/bin", ".volta/bin", ".bun/bin", "go/bin",
}
