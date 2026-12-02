package photos

// VerifySimilar vuelve a decodificar dos fotos y comprueba que sigan parecidas,
// justo antes de mandar una a la papelera: si algo cambió entre la búsqueda y
// ahora, no se toca nada.
func VerifySimilar(keep, del string) error {
	decoder := DiskDecoder{}
	kept, err := decoder.Hash(keep)
	if err != nil {
		return err
	}
	deleted, err := decoder.Hash(del)
	if err != nil {
		return err
	}
	if distance(kept.Hash, deleted.Hash) > photoThreshold {
		return errNoLongerSimilar
	}
	return nil
}
