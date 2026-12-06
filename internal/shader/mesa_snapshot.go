package shader

// Pure format conversion for captured task-owned Mesa data. It does not read or
// write any cache paths, and cannot publish or enable a library.
import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash/crc32"
)

var fozMagic = []byte{0x81, 'F', 'O', 'S', 'S', 'I', 'L', 'I', 'Z', 'E', 'D', 'B', 0, 0, 0, 6}

// MesaSnapshotFOZ converts complete Mesa DB v1 snapshots to a new FOZ v6 pair.
// The caller must separately verify the resulting library using the driver.
// Payloads stay opaque and unchanged; identities must match the expected header.
func MesaSnapshotFOZ(snapshots [][]byte, expectedDriverHeader []byte) (index, data []byte, err error) {
	if len(expectedDriverHeader) < 12 || expectedDriverHeader[0] != 1 {
		return nil, nil, fmt.Errorf("invalid expected Mesa identity")
	}
	end := 1
	for i := 0; i < 2; i++ {
		n := bytes.IndexByte(expectedDriverHeader[end:], 0)
		if n <= 0 {
			return nil, nil, fmt.Errorf("invalid Mesa driver strings")
		}
		end += n + 1
	}
	if len(expectedDriverHeader) != end+9 || (expectedDriverHeader[end] != 4 && expectedDriverHeader[end] != 8) {
		return nil, nil, fmt.Errorf("invalid Mesa driver header size")
	}
	index = append([]byte(nil), fozMagic...)
	data = append([]byte(nil), fozMagic...)
	seen := map[string][]byte{}
	shortKeys := map[string]string{}
	totalBytes := 0
	for _, blob := range snapshots {
		totalBytes += len(blob)
		if totalBytes > 128*1024*1024 {
			return nil, nil, fmt.Errorf("Mesa snapshots exceed memory limit")
		}
		if len(blob) < 20 || len(blob) > 64*1024*1024 || !bytes.Equal(blob[:8], []byte{'M', 'E', 'S', 'A', '_', 'D', 'B', 0}) || binary.LittleEndian.Uint32(blob[8:12]) != 1 {
			return nil, nil, fmt.Errorf("invalid Mesa DB snapshot")
		}
		for pos := 20; pos < len(blob); {
			if len(blob)-pos < 40 {
				return nil, nil, fmt.Errorf("truncated Mesa entry")
			}
			key := hex.EncodeToString(blob[pos : pos+32])[:40]
			crc := binary.LittleEndian.Uint32(blob[pos+32:])
			size := uint64(binary.LittleEndian.Uint32(blob[pos+36:]))
			pos += 40
			if size > uint64(len(blob)-pos) {
				return nil, nil, fmt.Errorf("truncated Mesa payload")
			}
			payload := blob[pos : pos+int(size)]
			pos += int(size)
			if crc32.ChecksumIEEE(payload)^uint32(0xffffffff) != crc {
				return nil, nil, fmt.Errorf("Mesa payload CRC mismatch")
			}
			if !bytes.HasPrefix(payload, expectedDriverHeader) {
				return nil, nil, fmt.Errorf("incompatible Mesa driver identity")
			}
			if old, ok := seen[key]; ok {
				if !bytes.Equal(old, payload) {
					return nil, nil, fmt.Errorf("conflicting Mesa short key")
				}
				continue
			}
			if previous, ok := shortKeys[key[:16]]; ok && previous != key {
				return nil, nil, fmt.Errorf("colliding FOZ lookup key")
			}
			shortKeys[key[:16]] = key
			seen[key] = payload
			offset := uint64(len(data) + 40)
			data = append(data, []byte(key)...)
			data = binary.LittleEndian.AppendUint32(data, uint32(size))
			data = binary.LittleEndian.AppendUint32(data, 1)
			data = binary.LittleEndian.AppendUint32(data, crc)
			data = binary.LittleEndian.AppendUint32(data, uint32(size))
			data = append(data, payload...)
			index = append(index, []byte(key)...)
			for _, v := range []uint32{8, 1, 0, 8} {
				index = binary.LittleEndian.AppendUint32(index, v)
			}
			index = binary.LittleEndian.AppendUint64(index, offset)
		}
	}
	return index, data, nil
}
