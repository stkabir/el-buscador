package mft

import (
	"encoding/binary"
	"errors"
	"unicode/utf16"
)

// Tipos de atributo que importan. Terminados en $ en la documentación de NTFS.
const (
	attrStandardInformation = 0x10
	attrFileName            = 0x30
	attrData                = 0x80
	attrIndexRoot           = 0x90
	attrIndexAllocation     = 0xA0
	attrReparsePoint        = 0xC0
	attrEnd                 = 0xFFFFFFFF
)

const (
	recordFlagInUse = 0x0001
	// fileAttrDirectory es FILE_ATTRIBUTE_DIRECTORY dentro de los atributos del
	// archivo, que vienen en $STANDARD_INFORMATION.
	fileAttrDirectory = 0x10
	// nameNamespaceDOS es un alias 8.3: solo se usa como último recurso.
	nameNamespaceDOS = 2
)

// parseRecord extrae lo que importa de un registro del MFT (1024 o 4096 bytes).
// ok=false cuando el registro no se puede fiar. Con isExtension, el registro
// pertenece a baseFrn y solo suma espacio; sus demás datos se ignoran.
//
// El búfer se corrige en el lugar: los últimos dos bytes de cada sector traen el
// número de secuencia y los originales viajan en el arreglo de corrección.
func parseRecord(buf []byte, index int64) (rec Record, inUse, isExtension bool, baseFrn uint64, ok bool) {
	if len(buf) < 0x38 || string(buf[:4]) != "FILE" {
		return rec, false, false, 0, false
	}
	usaOff := int(binary.LittleEndian.Uint16(buf[0x04:]))
	usaCount := int(binary.LittleEndian.Uint16(buf[0x06:]))
	if !applyFixups(buf, usaOff, usaCount, len(buf)) {
		return rec, false, false, 0, false
	}
	seq := binary.LittleEndian.Uint16(buf[0x10:])
	inUse = binary.LittleEndian.Uint16(buf[0x16:])&recordFlagInUse != 0
	baseFrn = binary.LittleEndian.Uint64(buf[0x20:])
	rec.Frn = uint64(index) | (uint64(seq) << 48)

	offset := int(binary.LittleEndian.Uint16(buf[0x14:]))
	if usaEnd := usaOff + usaCount*2; offset < usaEnd {
		offset = usaEnd
	}
	var dosName string
	var dosParent uint64
	for offset+16 <= len(buf) {
		attrType := binary.LittleEndian.Uint32(buf[offset:])
		if attrType == attrEnd {
			break
		}
		attrLen := int(binary.LittleEndian.Uint32(buf[offset+4:]))
		if attrLen < 16 || offset+attrLen > len(buf) {
			// Un atributo roto deja el resto del registro sin sentido.
			return rec, inUse, false, 0, false
		}
		nonResident := buf[offset+8] != 0
		nameLen := int(buf[offset+9])
		value := offset + int(binary.LittleEndian.Uint16(buf[offset+0x14:]))
		switch attrType {
		case attrStandardInformation:
			if !nonResident && nameLen == 0 {
				rec.Attrs |= binary.LittleEndian.Uint32(buf[value+0x20:])
				rec.Modified = int64(binary.LittleEndian.Uint64(buf[value+0x08:]))
				rec.Accessed = int64(binary.LittleEndian.Uint64(buf[value+0x18:]))
			}
		case attrFileName:
			if nonResident || nameLen != 0 {
				break
			}
			parent := binary.LittleEndian.Uint64(buf[value:])
			chars := int(buf[value+0x40])
			namespace := buf[value+0x41]
			end := value + 0x42 + chars*2
			if chars <= 0 || end > len(buf) {
				break
			}
			name := utf16ToString(buf[value+0x42 : end])
			if namespace == nameNamespaceDOS {
				// El alias corto solo sirve si no hay nombre largo.
				dosName, dosParent = name, parent
				break
			}
			if rec.Name == "" {
				rec.Name, rec.ParentFrn = name, parent
			}
			rec.Names++
		case attrData:
			// Solo el stream sin nombre: los streams alternos son otra cosa y el
			// recorrido normal tampoco los cuenta.
			if nameLen != 0 {
				break
			}
			if nonResident {
				rec.Allocated += int64(binary.LittleEndian.Uint64(buf[offset+0x28:]))
				if rec.Size == 0 {
					rec.Size = int64(binary.LittleEndian.Uint64(buf[offset+0x30:]))
				}
			}
			// Residente: no ocupa clusters y así también lo ve el recorrido normal.
		case attrIndexRoot, attrIndexAllocation:
			// Las carpetas no traen DIRECTORY en $STANDARD_INFORMATION: el índice
			// es lo que las delata. Con el bit puesto, el resto del código las
			// trata como al resto de carpetas del recorrido normal.
			rec.IsDir = true
			rec.Attrs |= fileAttrDirectory
		case attrReparsePoint:
			if !nonResident {
				rec.Tag = binary.LittleEndian.Uint32(buf[value:])
			}
		}
		offset += attrLen
	}
	// Sin nombre largo, el alias corto es mejor que nada: se muestra igual en el
	// Explorador.
	if rec.Name == "" && dosName != "" {
		rec.Name, rec.ParentFrn = dosName, dosParent
	}
	if rec.Attrs&fileAttrDirectory != 0 {
		rec.IsDir = true
	}
	if baseFrn != 0 {
		// Registro de extensión: pertenece a otro archivo, y solo sus clusters de
		// $DATA le suman espacio.
		return rec, inUse, true, baseFrn, true
	}
	return rec, inUse, false, 0, true
}

// applyFixups restaura los últimos dos bytes de cada sector. NTFS los reemplaza
// con su número de secuencia al escribir, para detectar escrituras cortadas, y
// guarda los originales en el arreglo de corrección. False si no cuadra: el
// registro quedó truncado o corrupto.
func applyFixups(buf []byte, usaOff, usaCount, recordSize int) bool {
	if usaOff < 0x2A || usaCount < 1 || usaOff+usaCount*2 > recordSize {
		return false
	}
	if usaCount != recordSize/512+1 {
		return false
	}
	seq := binary.LittleEndian.Uint16(buf[usaOff:])
	for i := 1; i < usaCount; i++ {
		at := i*512 - 2
		if binary.LittleEndian.Uint16(buf[at:]) != seq {
			return false
		}
		binary.LittleEndian.PutUint16(buf[at:], binary.LittleEndian.Uint16(buf[usaOff+i*2:]))
	}
	return true
}

func utf16ToString(b []byte) string {
	units := make([]uint16, len(b)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[i*2:])
	}
	return string(utf16.Decode(units))
}

// run es un tramo de clusters de un stream no residente: los VCN desde startVcn
// viven a partir del cluster lcn, contiguos.
type run struct {
	startVcn int64
	clusters int64
	lcn      int64
}

// dataRuns decodifica las extensiones de clusters del $DATA sin nombre de un
// registro ya corregido. Es lo que hace falta para leer la propia $MFT, cuyo
// registro 0 describe dónde está toda la tabla.
func dataRuns(record []byte) ([]run, error) {
	for offset := int(binary.LittleEndian.Uint16(record[0x14:])); offset+16 <= len(record); {
		attrType := binary.LittleEndian.Uint32(record[offset:])
		if attrType == attrEnd {
			break
		}
		attrLen := int(binary.LittleEndian.Uint32(record[offset+4:]))
		if attrLen < 16 || offset+attrLen > len(record) {
			return nil, errors.New("atributo roto en el registro de la MFT")
		}
		if attrType == attrData && record[offset+8] != 0 && record[offset+9] == 0 {
			return decodeRuns(record[offset+int(binary.LittleEndian.Uint16(record[offset+0x20:])) : offset+attrLen])
		}
		offset += attrLen
	}
	return nil, errors.New("el registro de la MFT no tiene un $DATA con extensiones")
}

// decodeRuns recorre la lista de extensiones de un stream. La posición relativa
// de cada tramo puede ser negativa: la MFT a veces se extiende hacia atrás.
func decodeRuns(runs []byte) ([]run, error) {
	var result []run
	var lcn, vcn int64
	for offset := 0; offset < len(runs); {
		header := runs[offset]
		if header == 0 {
			break
		}
		offset++
		lengthSize := int(header & 0x0F)
		offsetSize := int(header >> 4)
		if lengthSize == 0 || lengthSize > 8 || offsetSize > 8 || offset+lengthSize+offsetSize > len(runs) {
			return nil, errors.New("lista de extensiones de clusters rota")
		}
		clusters := int64(leUint(runs[offset : offset+lengthSize]))
		offset += lengthSize
		var relative int64
		if offsetSize > 0 {
			relative = leSigned(runs[offset : offset+offsetSize])
			offset += offsetSize
		}
		lcn += relative
		result = append(result, run{startVcn: vcn, clusters: clusters, lcn: lcn})
		vcn += clusters
	}
	return result, nil
}

func leUint(buf []byte) uint64 {
	value := uint64(0)
	for i, b := range buf {
		value |= uint64(b) << (8 * i)
	}
	return value
}

// leSigned lee un número pequeño con signo: el bit alto del último byte lo
// extiende, como hace NTFS en sus extensiones.
func leSigned(buf []byte) int64 {
	value := int64(leUint(buf))
	bits := 8 * len(buf)
	if bits < 64 && value>>uint(bits-1) != 0 {
		value -= 1 << uint(bits)
	}
	return value
}

// clustersNeeded es cuántos clusters ocupan size bytes, redondeado para arriba.
func clustersNeeded(size int64, bytesPerCluster uint32) int64 {
	cluster := int64(bytesPerCluster)
	return (size + cluster - 1) / cluster
}

// runCoverage es el total de clusters que cubren los tramos, contados sin huecos:
// los VCN son consecutivos si la lista está sana.
func runCoverage(runs []run) int64 {
	var total int64
	for _, run := range runs {
		total += run.clusters
	}
	return total
}
