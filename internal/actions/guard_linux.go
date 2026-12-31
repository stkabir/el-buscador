package actions

// homeFolders son las carpetas del usuario que nunca se borran completas. Las de otros
// idiomas salen de la configuración del sistema.
var homeFolders = []string{
	"Desktop", "Documents", "Downloads", "Music", "Pictures", "Public", "Templates", "Videos",
	"Escritorio", "Documentos", "Descargas", "Música", "Imágenes", "Público", "Plantillas", "Vídeos", "Videos",
	".cache", ".config", ".local", ".local/bin", ".local/share", ".local/state", ".var", ".var/app", "snap",
}

// keyFolders tienen llaves y contraseñas: tampoco se toca lo que hay dentro.
var keyFolders = []string{".ssh", ".gnupg", ".pki", ".local/share/keyrings"}

func isAppFolder(string, string) bool { return false }
