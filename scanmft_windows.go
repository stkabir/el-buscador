package main

import (
	"context"

	"el-buscador/internal/devtrash"
	"el-buscador/internal/disk"
	"el-buscador/internal/mft"
	"el-buscador/internal/scanner"
)

// scanFromMft lee la MFT del disco y arma el árbol con ella. Marca las fases
// para que la interfaz muestre qué está pasando: la lectura del índice trae su
// porcentaje real (se sabe cuánto mide la tabla), y el armado del árbol se
// anuncia aparte porque es lo que tarda después de leer.
func scanFromMft(ctx context.Context, drive string, tracker *scanner.Tracker) (*scanner.Result, error) {
	path := disk.Root(drive)
	tracker.SetCurrent(path)
	tracker.SetPhase(scanner.PhaseIndex)
	records, err := mft.Read(ctx, drive, func(rec mft.Record) {
		tracker.Count(rec.IsDir, rec.Allocated)
	}, func(read, total int64) {
		tracker.SetBytes(read, total)
	})
	if err != nil {
		return nil, err
	}
	tracker.SetPhase(scanner.PhaseBuild)
	result := scanner.Build(records, path, tracker, scanner.Options{SkipCandidates: devtrash.SkipForDuplicates})
	tracker.SetPhase("")
	return result, nil
}
