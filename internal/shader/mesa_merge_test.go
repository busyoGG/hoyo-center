package shader

import (
	"bytes"
	"testing"
)

func TestMergeMesaSnapshots(t *testing.T) {
	identity := append([]byte("\x01driver\x00RADV\x00\x08"), make([]byte, 8)...)
	payload := append(append([]byte(nil), identity...), []byte("original")...)
	first := snapshotFixture(payload, 1)
	second := snapshotFixture(append(append([]byte(nil), identity...), []byte("new")...), 2)
	idx, data, e := MesaSnapshotFOZ([][]byte{first}, identity)
	if e != nil {
		t.Fatal(e)
	}
	oldIdx, oldData := bytes.Clone(idx), bytes.Clone(data)
	nextIdx, nextData, e := MergeMesaSnapshots(idx, data, [][]byte{first, second}, identity)
	if e != nil {
		t.Fatal(e)
	}
	if len(nextIdx) != 16+2*64 || !bytes.Equal(oldIdx, idx) || !bytes.Equal(oldData, data) {
		t.Fatal("bad merge or source mutated")
	}
	if !bytes.Contains(nextData, []byte("original")) || !bytes.Contains(nextData, []byte("new")) {
		t.Fatal("payload lost")
	}
	for _, pair := range [][2][]byte{{idx[:len(idx)-1], data}, {idx, data[:len(data)-1]}, {idx, append(bytes.Clone(data[:len(data)-1]), 0)}} {
		if _, _, err := MergeMesaSnapshots(pair[0], pair[1], nil, identity); err == nil {
			t.Fatal("accepted invalid FOZ")
		}
	}
	conflict := snapshotFixture(append(append([]byte(nil), identity...), []byte("different")...), 1)
	if _, _, err := MergeMesaSnapshots(idx, data, [][]byte{conflict}, identity); err == nil {
		t.Fatal("accepted key conflict")
	}
}
