//go:build !windows

package main

import (
	"context"
	"errors"

	"el-buscador/internal/scanner"
)

// scanFromMft no se llega a usar: fuera de Windows mft.Available siempre es false.
func scanFromMft(context.Context, string, *scanner.Tracker) (*scanner.Result, error) {
	return nil, errors.New("el índice NTFS solo se lee en Windows")
}
