package shader

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"testing"
)

func snapshotFixture(payload []byte, key byte) []byte {
	b := append([]byte("MESA_DB\x00"), 1, 0, 0, 0)
	b = append(b, make([]byte, 8)...)
	b = append(b, bytes.Repeat([]byte{key}, 32)...)
	b = binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(payload)^uint32(0xffffffff))
	b = binary.LittleEndian.AppendUint32(b, uint32(len(payload)))
	return append(b, payload...)
}
func TestMesaSnapshotFOZ(t *testing.T) {
	identity := append([]byte("\x01driver\x00RADV\x00\x08"), make([]byte, 8)...)
	payload := append(append([]byte(nil), identity...), []byte("opaque compiled data")...)
	blob := snapshotFixture(payload, 0xab)
	idx, data, err := MesaSnapshotFOZ([][]byte{blob, blob}, identity)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx) != 80 || !bytes.HasPrefix(data, fozMagic) || !bytes.HasSuffix(data, payload) || binary.LittleEndian.Uint64(idx[72:]) != 56 {
		t.Fatal("invalid FOZ framing")
	}
	for _, tc := range []struct {
		name   string
		blobs  [][]byte
		header []byte
	}{
		{"truncated", [][]byte{blob[:len(blob)-1]}, identity},
		{"conflict", [][]byte{blob, snapshotFixture(append(payload, 'x'), 0xab)}, identity},
		{"identity", [][]byte{blob}, []byte("\x01different-driver-identity")},
		{"header", [][]byte{[]byte("no")}, identity},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, e := MesaSnapshotFOZ(tc.blobs, tc.header); e == nil {
				t.Fatal("accepted invalid snapshot")
			}
		})
	}
	broken := append([]byte(nil), blob...)
	broken[len(broken)-1] ^= 1
	if _, _, e := MesaSnapshotFOZ([][]byte{broken}, identity); e == nil {
		t.Fatal("accepted bad CRC")
	}
}

func TestMesaSnapshotRejectsLookupCollision(t *testing.T) {
	identity := append([]byte("\x01driver\x00RADV\x00\x08"), make([]byte, 8)...)
	payload := append(append([]byte(nil), identity...), byte(1))
	first := snapshotFixture(payload, 0xab)
	second := append([]byte(nil), first...)
	second[28] ^= 1 // same first 64 key bits, different full key
	if _, _, err := MesaSnapshotFOZ([][]byte{first, second}, identity); err == nil {
		t.Fatal("accepted colliding FOZ lookup keys")
	}
	for _, bad := range [][]byte{identity[:len(identity)-1], append(append([]byte(nil), identity...), 0), []byte("\x01abcdefghijk")} {
		if _, _, err := MesaSnapshotFOZ(nil, bad); err == nil {
			t.Fatal("accepted malformed expected identity")
		}
	}
}
