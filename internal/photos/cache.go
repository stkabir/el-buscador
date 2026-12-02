package photos

import (
	"database/sql"
	"os"
	"strconv"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

const cacheSchema = `CREATE TABLE IF NOT EXISTS phashes (
	path TEXT PRIMARY KEY,
	size INTEGER NOT NULL,
	modified INTEGER NOT NULL,
	hash TEXT NOT NULL,
	width INTEGER NOT NULL,
	height INTEGER NOT NULL
)`

// Cache recuerda huellas por ruta + tamaño + fecha, para no redecodificar lo que
// no cambió y poder continuar una búsqueda cancelada. Un Cache nil funciona como
// caché vacía: perderla solo hace la búsqueda más lenta, nunca debe impedirla.
type Cache struct {
	db *sql.DB

	mu      sync.Mutex
	pending []cacheRow
}

type cacheRow struct {
	file    File
	photo   Photo
}

// OpenCache abre la caché. Si el archivo está dañado lo recrea, y si aun así
// falla devuelve nil.
func OpenCache(path string) *Cache {
	if cache := openCache(path); cache != nil {
		return cache
	}
	for _, suffix := range []string{"", "-journal", "-wal", "-shm"} {
		os.Remove(path + suffix)
	}
	return openCache(path)
}

func openCache(path string) *Cache {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(cacheSchema); err != nil {
		db.Close()
		return nil
	}
	var check string
	if err := db.QueryRow(`PRAGMA quick_check(1)`).Scan(&check); err != nil || check != "ok" {
		db.Close()
		return nil
	}
	return &Cache{db: db}
}

// hashCached busca la huella guardada y si no existe la calcula y la anota. ok
// dice si la imagen se pudo leer.
func hashCached(cache *Cache, decoder Decoder, file File) (Photo, bool, error) {
	if cache != nil {
		if photo, ok := cache.get(file); ok {
			return photo, true, nil
		}
	}
	photo, err := decoder.Hash(file.Path)
	if err != nil {
		return Photo{}, false, err
	}
	photo.Size = file.Size
	if cache != nil {
		cache.put(file, photo)
	}
	return photo, true, nil
}

func (c *Cache) get(file File) (Photo, bool) {
	if c == nil {
		return Photo{}, false
	}
	// Lo pendiente aún no llegó a la tabla: se revisa primero.
	c.mu.Lock()
	for _, row := range c.pending {
		if row.file.Path == file.Path && row.file.Size == file.Size && row.file.Modified == file.Modified {
			photo := row.photo
			c.mu.Unlock()
			return photo, true
		}
	}
	c.mu.Unlock()
	var hash string
	var width, height int64
	err := c.db.QueryRow(`SELECT hash, width, height FROM phashes WHERE path = ? AND size = ? AND modified = ?`,
		file.Path, file.Size, file.Modified).Scan(&hash, &width, &height)
	if err != nil || len(hash) != 16 {
		return Photo{}, false
	}
	value, err := strconv.ParseUint(hash, 16, 64)
	if err != nil {
		return Photo{}, false
	}
	return Photo{Path: file.Path, Size: file.Size, Hash: value, Width: int(width), Height: int(height)}, true
}

func (c *Cache) put(file File, photo Photo) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.pending = append(c.pending, cacheRow{file: file, photo: photo})
	needFlush := len(c.pending) >= 200
	c.mu.Unlock()
	if needFlush {
		c.Flush()
	}
}

// Flush escribe lo pendiente en tandas: una cancelación no pierde lo calculado.
func (c *Cache) Flush() {
	if c == nil {
		return
	}
	c.mu.Lock()
	rows := c.pending
	c.pending = nil
	c.mu.Unlock()
	if len(rows) == 0 {
		return
	}
	tx, err := c.db.Begin()
	if err != nil {
		return
	}
	for _, row := range rows {
		hash := hashHex(row.photo.Hash)
		if _, err := tx.Exec(`INSERT INTO phashes (path, size, modified, hash, width, height) VALUES (?1, ?2, ?3, ?4, ?5, ?6)
			ON CONFLICT(path) DO UPDATE SET size = ?2, modified = ?3, hash = ?4, width = ?5, height = ?6`,
			row.file.Path, row.file.Size, row.file.Modified, hash, row.photo.Width, row.photo.Height); err != nil {
			tx.Rollback()
			return
		}
	}
	tx.Commit()
}

// Close escribe lo pendiente y cierra.
func (c *Cache) Close() {
	if c == nil {
		return
	}
	c.Flush()
	c.db.Close()
}

func hashHex(hash uint64) string {
	var digits [16]byte
	const hexChars = "0123456789abcdef"
	for i := 15; i >= 0; i-- {
		digits[i] = hexChars[hash&0xF]
		hash >>= 4
	}
	return string(digits[:])
}

// parseHash recompone una huella guardada.
func parseHash(hex string) (uint64, bool) {
	if len(hex) != 16 || strings.ContainsAny(hex, "gGhIiJjKkLlMmNnOoPpQqRrSsTtUuVvWwXxYyZz") {
		return 0, false
	}
	value, err := strconv.ParseUint(hex, 16, 64)
	return value, err == nil
}
