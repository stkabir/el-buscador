// Package actions es lo único de la app que modifica el disco. Solo manda a la
// papelera o ejecuta comandos oficiales de limpieza, y valida cada ruta justo antes.
package actions

import (
	"errors"

	"el-buscador/internal/paths"
	"el-buscador/internal/rules"
)

// Code dice por qué no se tocó un elemento. La interfaz lo traduce.
type Code string

const (
	CodeNotScanned   Code = "notScanned"
	CodeInvalidPath  Code = "invalidPath"
	CodeProtected    Code = "protected"
	CodeMissing      Code = "missing"
	CodeLink         Code = "link"
	CodeChanged      Code = "changed"
	CodeKeep         Code = "keep"
	CodeUnclassified Code = "unclassified"
	CodeManual       Code = "manual"
	CodeNeedsConfirm Code = "needsConfirm"
	CodeTooBig       Code = "tooBig"
	CodeBinOff       Code = "binOff"
	// CodeBinFull: cabría en una papelera vacía, pero hoy haría que el sistema descarte
	// lo que ya tiene.
	CodeBinFull      Code = "binFull"
	CodeBinRejected  Code = "binRejected"
	CodeInUse        Code = "inUse"
	CodeNoPermission Code = "noPermission"
	CodeToolMissing  Code = "toolMissing"
	CodeToolFailed   Code = "toolFailed"
	CodeCanceled     Code = "canceled"
	CodeFailed       Code = "failed"
	// CodeNotDuplicate: la copia ya no es idéntica. CodeNoCopyLeft: la copia que se
	// conserva ya no está intacta, así que borrar dejaría sin ninguna.
	CodeNotDuplicate Code = "notDuplicate"
	CodeNoCopyLeft   Code = "noCopyLeft"
)

// Refused es una negativa a tocar una ruta.
type Refused struct{ Code Code }

func (r *Refused) Error() string { return "rechazado: " + string(r.Code) }

func refuse(code Code) error { return &Refused{Code: code} }

// Refuse crea una negativa desde otro paquete.
func Refuse(code Code) error { return refuse(code) }

// CodeOf devuelve el motivo de una negativa, o "" si err es otra cosa.
func CodeOf(err error) Code {
	var refused *Refused
	if errors.As(err, &refused) {
		return refused.Code
	}
	return ""
}

// Classifier devuelve el semáforo actual de una ruta. El segundo valor es false si
// no hay regla.
type Classifier func(path string, isDir bool) (rules.Advice, bool)

// Guard decide si una ruta se puede limpiar en este momento.
type Guard struct {
	Env      rules.Env
	Classify Classifier
	// Scanned dice si el escaneo vio la ruta y si era carpeta. Nil no lo comprueba.
	Scanned func(path string) (isDir, known bool)
}

// Checked es lo que Guard comprobó de una ruta.
type Checked struct {
	IsDir  bool
	Advice rules.Advice
}

// Check valida path contra el disco actual, nunca contra el escaneo, que puede estar
// viejo. Un elemento Revisar exige confirmedReview.
func (g Guard) Check(path string, confirmedReview bool) (Checked, error) {
	if !isPlainPath(path) {
		return Checked{}, refuse(CodeInvalidPath)
	}
	if isProtected(g.Env, path) {
		return Checked{}, refuse(CodeProtected)
	}
	var scannedDir bool
	if g.Scanned != nil {
		var known bool
		if scannedDir, known = g.Scanned(path); !known {
			return Checked{}, refuse(CodeNotScanned)
		}
	}

	info, err := inspect(path)
	if err != nil {
		return Checked{}, err
	}
	if info.link {
		return Checked{}, refuse(CodeLink)
	}
	if g.Scanned != nil && info.isDir != scannedDir {
		return Checked{}, refuse(CodeChanged)
	}
	// Distinta ruta real significa un enlace en algún padre o un nombre corto
	// (PROGRA~1): lo validado arriba no sería lo que se va a borrar.
	final, err := finalPath(path)
	if err != nil {
		return Checked{}, err
	}
	if !paths.Same(final, path) {
		return Checked{}, refuse(CodeLink)
	}
	if !isFixedDrive(path) {
		return Checked{}, refuse(CodeInvalidPath)
	}

	advice, ok := g.Classify(path, info.isDir)
	checked := Checked{IsDir: info.isDir, Advice: advice}
	switch {
	case !ok:
		return checked, refuse(CodeUnclassified)
	case advice.Level == rules.LevelKeep:
		return checked, refuse(CodeKeep)
	case advice.Manual:
		return checked, refuse(CodeManual)
	case advice.Level == rules.LevelReview && !confirmedReview:
		return checked, refuse(CodeNeedsConfirm)
	case advice.Level != rules.LevelSafe && advice.Level != rules.LevelReview:
		return checked, refuse(CodeUnclassified)
	}
	return checked, nil
}

type pathInfo struct {
	isDir bool
	link  bool
}
