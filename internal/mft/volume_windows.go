package mft

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// fsctlGetNtfsVolumeData pregunta por los tamaños del volumen NTFS.
	fsctlGetNtfsVolumeData = 0x00090064
	// fsctlGetNtfsFileRecord lee un registro del MFT por su referencia.
	fsctlGetNtfsFileRecord = 0x00090068
	// mib y readChunk: el bloque de lectura es múltiplo de los dos tamaños de
	// registro que hay (1024 y 4096), así que ningún registro se corta.
	mib       = 1024 * 1024
	readChunk = 16 * mib
	// metaRecords son los registros de sistema del inicio de la MFT: $MFT,
	// $LogFile y compañía. No aparecen en el recorrido normal, así que tampoco aquí.
	metaRecords = 16
	// rootFrn es la referencia de la carpeta raíz del volumen.
	rootFrn = 5
	// frnMask saca el número de registro de una referencia completa: los bits altos
	// traen el número de secuencia.
	frnMask = 0x0000FFFFFFFFFFFF
)

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")
var procGetVolumeInformation = kernel32.NewProc("GetVolumeInformationW")

// volumeData es lo que se necesita de NTFS_VOLUME_DATA_BUFFER.
type volumeData struct {
	bytesPerCluster    uint32
	bytesPerFileRecord uint32
	mftValidDataLength int64
	mftStartLcn        int64
}

// Available dice si conviene intentar el MFT: administrador y NTFS. Sin ellos, el
// recorrido normal es lo correcto.
func Available(drive string) bool {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return false
	}
	return fileSystem(drive) == "NTFS"
}

func fileSystem(drive string) string {
	root, err := windows.UTF16PtrFromString(drive + `\`)
	if err != nil {
		return ""
	}
	var name [64]uint16
	r1, _, _ := procGetVolumeInformation.Call(
		uintptr(unsafe.Pointer(root)), 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)),
	)
	if r1 == 0 {
		return ""
	}
	return windows.UTF16ToString(name[:])
}

// Read lee la MFT completa del disco y devuelve sus registros: archivos y carpetas,
// sin la raíz ni los metafiles. onRecord recibe cada registro útil para pintar el
// avance; puede ser nil. onProgress recibe los bytes de la tabla ya leídos y su
// total — que es lo único que da un porcentaje de verdad — por cada bloque; puede
// ser nil.
//
// Windows no deja abrir $MFT por su nombre, así que se lee del handle del volumen:
// el registro 0 de la MFT trae sus propias extensiones de clusters, y por ahí va
// toda la tabla.
func Read(ctx context.Context, drive string, onRecord func(Record), onProgress func(read, total int64)) ([]Record, error) {
	volume, err := openVolume(drive)
	if err != nil {
		return nil, fmt.Errorf("abrir el volumen %s: %w", drive, err)
	}
	defer windows.CloseHandle(volume)
	volData, err := readVolumeData(volume)
	if err != nil {
		return nil, err
	}
	recordSize := int(volData.bytesPerFileRecord)
	if recordSize <= 0 || volData.bytesPerCluster == 0 {
		return nil, fmt.Errorf("tamaño de registro del MFT no soportado: %d", volData.bytesPerFileRecord)
	}
	valid := volData.mftValidDataLength
	if valid <= 0 {
		return nil, errors.New("la MFT reporta longitud válida cero")
	}

	// El registro 0 es el de la propia $MFT: sus extensiones de clusters dicen
	// dónde están todas las partes de la tabla.
	head := make([]byte, recordSize)
	if err := readVolumeAt(volume, volData.mftStartLcn*int64(volData.bytesPerCluster), head); err != nil {
		return nil, fmt.Errorf("leer el primer registro de la MFT: %w", err)
	}
	if _, _, _, _, ok := parseRecord(head, 0); !ok {
		return nil, errors.New("el primer registro de la MFT no se puede leer")
	}
	runs, err := dataRuns(head)
	if err != nil {
		return nil, err
	}
	if total := clustersNeeded(valid, volData.bytesPerCluster); runCoverage(runs) < total {
		return nil, fmt.Errorf("las extensiones de la MFT cubren %d clusters y hacen falta %d", runCoverage(runs), total)
	}
	// Los VCN de la MFT son consecutivos. Con un hueco no hay forma de saber qué
	// registros faltan: es mejor caer al recorrido normal que entregar un índice
	// con números de registro corridos.
	for i, run := range runs {
		want := int64(0)
		if i > 0 {
			want = runs[i-1].startVcn + runs[i-1].clusters
		}
		if run.startVcn != want {
			return nil, fmt.Errorf("la MFT tiene huecos entre extensiones: VCN %d, esperaba %d", run.startVcn, want)
		}
	}

	records := make([]Record, 0, valid/int64(recordSize))
	var extra []extension
	var readTotal, logical int64
	var pending []byte
	chunk := make([]byte, readChunk)
	cluster := int64(volData.bytesPerCluster)
	// flush procesa los registros completos de un bloque de bytes lógicos. El
	// índice de cada registro sale de su posición lógica, no del orden de lectura:
	// la MFT puede venir en varios tramos.
	flush := func(data []byte, base int64) {
		for offset := 0; offset+recordSize <= len(data); offset += recordSize {
			recordIndex := (base + int64(offset)) / int64(recordSize)
			rec, inUse, isExtension, baseFrn, ok := parseRecord(data[offset:offset+recordSize], recordIndex)
			if !ok || !inUse || recordIndex < metaRecords {
				continue
			}
			if isExtension {
				// Registro de extensión: sus clusters de $DATA le pertenecen al
				// archivo base, y también el $REPARSE_POINT y hasta el nombre
				// cuando el registro base desbordó.
				item := extension{frn: baseFrn, allocated: rec.Allocated, tag: rec.Tag, hasTag: rec.Tag != 0}
				if rec.Name != "" {
					item.name, item.parent, item.names, item.hasName = rec.Name, rec.ParentFrn, rec.Names, true
				}
				if item.allocated != 0 || item.hasTag || item.hasName {
					extra = append(extra, item)
				}
				continue
			}
			if rec.Name == "" || (!rec.IsDir && rec.ParentFrn == 0) {
				continue
			}
			if onRecord != nil {
				onRecord(rec)
			}
			records = append(records, rec)
		}
		pending = append(pending[:0], data[len(data)/recordSize*recordSize:]...)
	}
	for _, run := range runs {
		for left := run.clusters * cluster; left > 0 && readTotal < valid; {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			take := min(int64(len(chunk)), left)
			if over := readTotal + take - valid; over > 0 {
				take -= over
			}
			if take <= 0 {
				break
			}
			offset := run.lcn*cluster + (run.clusters*cluster - left)
			if err := readVolumeAt(volume, offset, chunk[:take]); err != nil {
				return nil, fmt.Errorf("leer la MFT: %w", err)
			}
			readTotal += take
			left -= take
			if onProgress != nil {
				onProgress(readTotal, valid)
			}
			if len(pending) == 0 {
				flush(chunk[:take], logical)
			} else {
				// Un registro puede quedar cortado al final de un run: se junta
				// con lo que sigue antes de procesar.
				joined := make([]byte, 0, len(pending)+int(take))
				joined = append(joined, pending...)
				joined = append(joined, chunk[:take]...)
				flush(joined, logical-int64(len(pending)))
			}
			logical += take
		}
	}
	if logical/int64(recordSize) < valid/int64(recordSize) {
		return nil, fmt.Errorf("la MFT quedó corta: %d de %d registros", logical/int64(recordSize), valid/int64(recordSize))
	}
	mergeExtensions(records, extra)
	return records, nil
}

// extension es lo que un registro de extensión le aporta a un registro base: los
// clusters de un archivo enorme y muy fragmentado, la etiqueta de reparse de una
// carpeta que desbordó su registro, o hasta el nombre del archivo cuando NTFS
// movió el $FILE_NAME fuera del registro base.
type extension struct {
	frn       uint64
	allocated int64
	tag       uint32
	hasTag    bool
	name      string
	parent    uint64
	names     int
	hasName   bool
}

func mergeExtensions(records []Record, extra []extension) {
	if len(extra) == 0 {
		return
	}
	byFrn := make(map[uint64]extension, len(extra))
	for _, item := range extra {
		merged := byFrn[item.frn]
		merged.allocated += item.allocated
		if item.hasTag {
			merged.tag, merged.hasTag = item.tag, true
		}
		if item.hasName {
			merged.name, merged.parent, merged.names, merged.hasName = item.name, item.parent, item.names, true
		}
		byFrn[item.frn] = merged
	}
	for i := range records {
		merged, ok := byFrn[records[i].Frn]
		if !ok {
			continue
		}
		records[i].Allocated += merged.allocated
		if merged.hasTag && records[i].Tag == 0 {
			records[i].Tag = merged.tag
		}
		if merged.hasName && records[i].Name == "" {
			records[i].Name, records[i].ParentFrn, records[i].Names = merged.name, merged.parent, merged.names
		}
	}
}

// volumePath arma la ruta con el prefijo de rutas largas, sin duplicarlo.
func volumePath(path string) *uint16 {
	if !strings.HasPrefix(path, `\\`) {
		path = `\\?\` + path
	}
	return utf16ptr(path)
}

func openVolume(drive string) (windows.Handle, error) {
	return windows.CreateFile(
		volumePath(`\\.\`+drive),
		windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		0,
		0,
	)
}

// DumpRecordRaw devuelve el registro crudo del MFT, con sus bytes de corrección
// ya restaurados. Es para diagnóstico.
func DumpRecordRaw(drive string, frn uint64) ([]byte, error) {
	volume, err := openVolume(drive)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(volume)
	volData, err := readVolumeData(volume)
	if err != nil {
		return nil, err
	}
	recordSize := int(volData.bytesPerFileRecord)
	input := make([]byte, 8)
	binary.LittleEndian.PutUint64(input, frn)
	output := make([]byte, recordSize+16)
	var returned uint32
	if err := windows.DeviceIoControl(volume, fsctlGetNtfsFileRecord, &input[0], 8, &output[0], uint32(len(output)), &returned, nil); err != nil {
		return nil, fmt.Errorf("leer el registro %x: %w", frn, err)
	}
	length := int(binary.LittleEndian.Uint32(output[0:4]))
	if length < recordSize || 4+length > len(output) {
		return nil, fmt.Errorf("el registro %x llegó con %d bytes", frn, length)
	}
	raw := make([]byte, length)
	copy(raw, output[4:4+length])
	usaOff := int(binary.LittleEndian.Uint16(raw[0x04:]))
	usaCount := int(binary.LittleEndian.Uint16(raw[0x06:]))
	applyFixups(raw, usaOff, usaCount, length)
	return raw, nil
}

// DumpRecord lee un registro del MFT por su referencia, parseado igual que en la
// lectura completa. Es para diagnóstico: con el flujo normal no se usa. Si el
// número no tiene registro en uso, el volumen devuelve el registro anterior más
// cercano; found lo dice.
func DumpRecord(drive string, frn uint64) (rec Record, found bool, err error) {
	volume, err := openVolume(drive)
	if err != nil {
		return rec, false, err
	}
	defer windows.CloseHandle(volume)
	volData, err := readVolumeData(volume)
	if err != nil {
		return rec, false, err
	}
	recordSize := int(volData.bytesPerFileRecord)
	input := make([]byte, 8)
	binary.LittleEndian.PutUint64(input, frn)
	output := make([]byte, recordSize+16)
	var returned uint32
	if err := windows.DeviceIoControl(volume, fsctlGetNtfsFileRecord, &input[0], 8, &output[0], uint32(len(output)), &returned, nil); err != nil {
		return rec, false, fmt.Errorf("leer el registro %x: %w", frn, err)
	}
	if returned < 8 {
		return rec, false, fmt.Errorf("el volumen devolvió %d bytes para el registro %x", returned, frn)
	}
	length := int(binary.LittleEndian.Uint32(output[0:4]))
	if length < recordSize || 4+length > len(output) {
		return rec, false, fmt.Errorf("el registro %x llegó con %d bytes", frn, length)
	}
	// El registro devuelto puede ser el de otra referencia si el pedido no está en
	// uso: el número de secuencia del encabezado lo confirma.
	parsed, _, _, _, ok := parseRecord(output[4:4+length], int64(frn&frnMask))
	return parsed, ok && parsed.Frn&frnMask == frn&frnMask, nil
}

func utf16ptr(path string) *uint16 {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		// Las rutas que armamos aquí no fallan; si fallaran, un puntero vacío
		// produce un error claro en CreateFile.
		return nil
	}
	return ptr
}

// readVolumeAt lee del volumen en el byte indicado. Los offsets pueden pasar de
// 4 GB, así que van divididos en la parte alta.
func readVolumeAt(handle windows.Handle, offset int64, buf []byte) error {
	low := int32(offset & 0xFFFFFFFF)
	high := int32((offset >> 32) & 0xFFFFFFFF)
	if _, err := windows.SetFilePointer(handle, low, &high, windows.FILE_BEGIN); err != nil {
		return err
	}
	var done uint32
	if err := windows.ReadFile(handle, buf, &done, nil); err != nil {
		return err
	}
	if int(done) != len(buf) {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func readVolumeData(handle windows.Handle) (volumeData, error) {
	var raw [128]byte
	var returned uint32
	err := windows.DeviceIoControl(
		handle, fsctlGetNtfsVolumeData,
		nil, 0,
		&raw[0], uint32(len(raw)),
		&returned, nil,
	)
	if err != nil {
		return volumeData{}, fmt.Errorf("consultar el volumen NTFS: %w", err)
	}
	if returned < 0x60 {
		return volumeData{}, fmt.Errorf("el volumen devolvió %d bytes de datos", returned)
	}
	return volumeData{
		bytesPerCluster:    binary.LittleEndian.Uint32(raw[0x2C:]),
		bytesPerFileRecord: binary.LittleEndian.Uint32(raw[0x30:]),
		mftValidDataLength: int64(binary.LittleEndian.Uint64(raw[0x38:])),
		mftStartLcn:        int64(binary.LittleEndian.Uint64(raw[0x40:])),
	}, nil
}
