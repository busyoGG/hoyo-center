package shader

import (
	"encoding/binary"
	"testing"
)

func twoChunkFixture(first, second string) []byte {
	b := make([]byte, 72)
	copy(b, "DXBC")
	binary.LittleEndian.PutUint32(b[24:], 72)
	binary.LittleEndian.PutUint32(b[28:], 2)
	binary.LittleEndian.PutUint32(b[32:], 40)
	binary.LittleEndian.PutUint32(b[36:], 56)
	copy(b[40:], first)
	binary.LittleEndian.PutUint32(b[44:], 8)
	binary.LittleEndian.PutUint32(b[48:], 0x50)
	copy(b[56:], second)
	binary.LittleEndian.PutUint32(b[60:], 8)
	binary.LittleEndian.PutUint32(b[64:], 0x50)
	return b
}
func TestBytecodeContainerStructure(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		ok   bool
	}{
		{"valid distinct metadata", twoChunkFixture("SHDR", "STAT"), true},
		{"duplicate tag", twoChunkFixture("SHDR", "SHDR"), false},
		{"two code tags", twoChunkFixture("SHDR", "SHEX"), false},
		{"non-ascii metadata", twoChunkFixture("SHDR", string([]byte{230, 65, 65, 65})), false},
		{"control metadata", twoChunkFixture("SHDR", string([]byte{0, 65, 65, 65})), false},
	}
	overlap := twoChunkFixture("SHDR", "STAT")
	binary.LittleEndian.PutUint32(overlap[44:], 24)
	tests = append(tests, struct {
		name string
		data []byte
		ok   bool
	}{"overlap", overlap, false})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := BytecodeStage(tt.data)
			if (err == nil) != tt.ok {
				t.Fatalf("ok=%v error=%v", tt.ok, err)
			}
		})
	}
}
