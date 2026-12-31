package actions

// CodeNotSynced: la ruta no está en una carpeta que se sincronice con la nube.
const CodeNotSynced Code = "notSynced"

// FreeUpResult dice qué pasó al liberar espacio. Requested es lo que se le pidió al
// programa de la nube: lo saca del disco en segundo plano, y puede negarse con lo que
// aún no termina de subir.
type FreeUpResult struct {
	Files     int64 `json:"files"`
	Requested int64 `json:"requested"`
	// Already ya estaba solo en la nube.
	Already int64 `json:"already"`
	// Pending aún no termina de subir: se queda en el disco.
	Pending int64 `json:"pending"`
	// Local no está administrado por la nube, así que no se tocó.
	Local  int64 `json:"local"`
	Failed int64 `json:"failed"`
	// Canceled indica que se detuvo: lo pedido hasta ahí sigue pedido.
	Canceled bool `json:"canceled"`
	// Code no vacío dice por qué no se pudo ni empezar.
	Code Code `json:"code"`
}
