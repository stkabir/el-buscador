package paths

import "os"

const foldsCase = true

func dataRoot() string { return os.Getenv("LOCALAPPDATA") }

// ExtendPATH no hace falta en Windows: las apps heredan el PATH del usuario.
func ExtendPATH() {}
