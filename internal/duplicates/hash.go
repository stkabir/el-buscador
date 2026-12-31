package duplicates

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"

	"lukechampine.com/blake3"
)

const (
	partialChunk = 64 * 1024
	readBuffer   = 1024 * 1024
	hashBytes    = 32
)

// ErrLink significa que la ruta apunta a otro lugar.
var ErrLink = errors.New("es un enlace")

// DiskReader lee del disco real.
type DiskReader struct{}

func newHash() hash.Hash { return blake3.New(hashBytes, nil) }

func sumHex(h hash.Hash) string { return hex.EncodeToString(h.Sum(nil)) }

// Partial lee el principio y el final. Dos archivos distintos suelen diferir ahí, y
// así se evita leerlos completos.
func (DiskReader) Partial(ctx context.Context, file File) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	f, info, err := openForRead(file.Path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	size := sizeOf(info)
	if size != file.Size {
		return "", fmt.Errorf("%q cambió de tamaño", file.Path)
	}
	h := newHash()
	if size <= 2*partialChunk {
		if _, err := io.Copy(h, f); err != nil {
			return "", err
		}
		return sumHex(h), nil
	}
	if _, err := io.Copy(h, io.NewSectionReader(f, 0, partialChunk)); err != nil {
		return "", err
	}
	if _, err := io.Copy(h, io.NewSectionReader(f, size-partialChunk, partialChunk)); err != nil {
		return "", err
	}
	return sumHex(h), nil
}

// Full lee todo el contenido, y se puede cancelar entre bloques.
func (DiskReader) Full(ctx context.Context, file File, onBytes func(int64)) (string, error) {
	f, info, err := openForRead(file.Path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if sizeOf(info) != file.Size {
		return "", fmt.Errorf("%q cambió de tamaño", file.Path)
	}
	return hashStream(ctx, f, onBytes)
}

func hashStream(ctx context.Context, r io.Reader, onBytes func(int64)) (string, error) {
	h := newHash()
	buffer := make([]byte, readBuffer)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := r.Read(buffer)
		if n > 0 {
			h.Write(buffer[:n])
			if onBytes != nil {
				onBytes(int64(n))
			}
		}
		if errors.Is(err, io.EOF) {
			return sumHex(h), nil
		}
		if err != nil {
			return "", err
		}
	}
}
