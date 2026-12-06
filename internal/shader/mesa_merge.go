package shader

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash/crc32"
)

// MergeMesaSnapshots produces new bytes only. Neither source is mutated. The
// result is a candidate, never proof of a ready driver cache.
func MergeMesaSnapshots(index, data []byte, snapshots [][]byte, identity []byte) ([]byte, []byte, error) {
	if len(index) < 16 || len(index) > 64*1024*1024 || len(data) < 16 || !bytes.Equal(index[:16], fozMagic) || !bytes.Equal(data[:16], fozMagic) || (len(index)-16)%64 != 0 || len(data) > 128*1024*1024 {
		return nil, nil, fmt.Errorf("invalid/oversized FOZ source")
	}
	base := append([]byte("MESA_DB\x00"), 1, 0, 0, 0)
	base = append(base, make([]byte, 8)...)
	for pos := 16; pos < len(index); pos += 64 {
		key := index[pos : pos+40]
		decoded, e := hex.DecodeString(string(key))
		if e != nil || len(decoded) != 20 || string(key) != hex.EncodeToString(decoded) {
			return nil, nil, fmt.Errorf("invalid FOZ key")
		}
		if !bytes.Equal(index[pos+40:pos+56], []byte{8, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 8, 0, 0, 0}) {
			return nil, nil, fmt.Errorf("invalid FOZ index header")
		}
		offset := binary.LittleEndian.Uint64(index[pos+56:])
		if offset < 56 || offset > uint64(len(data))-16 {
			return nil, nil, fmt.Errorf("invalid FOZ offset")
		}
		off := int(offset)
		if !bytes.Equal(data[off-40:off], key) {
			return nil, nil, fmt.Errorf("FOZ key mismatch")
		}
		size := uint64(binary.LittleEndian.Uint32(data[off:]))
		format := binary.LittleEndian.Uint32(data[off+4:])
		crc := binary.LittleEndian.Uint32(data[off+8:])
		unc := binary.LittleEndian.Uint32(data[off+12:])
		if size > uint64(len(data)-off-16) || format != 1 || uint64(unc) != size {
			return nil, nil, fmt.Errorf("invalid FOZ payload bounds")
		}
		payload := data[off+16 : off+16+int(size)]
		if crc32.ChecksumIEEE(payload)^uint32(0xffffffff) != crc {
			return nil, nil, fmt.Errorf("FOZ CRC mismatch")
		}
		// FOZ stores only the first 20 bytes of Mesa's key. Preserve that prefix;
		// zero padding is temporary and is discarded again by MesaSnapshotFOZ.
		base = append(base, decoded...)
		base = append(base, make([]byte, 12)...)
		base = binary.LittleEndian.AppendUint32(base, crc)
		base = binary.LittleEndian.AppendUint32(base, uint32(size))
		base = append(base, payload...)
		if len(base) > 64*1024*1024 {
			return nil, nil, fmt.Errorf("FOZ merge exceeds snapshot limit")
		}
	}
	all := make([][]byte, 0, len(snapshots)+1)
	all = append(all, base)
	all = append(all, snapshots...)
	return MesaSnapshotFOZ(all, identity)
}
