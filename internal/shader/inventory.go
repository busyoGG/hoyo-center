package shader

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Inventory describes bytecode coverage, not graphics-pipeline coverage.
type Inventory struct {
	Files               int
	Stages              map[string]int
	MissingStagePairing []string
}

func BytecodeStage(b []byte) (string, error) {
	return bytecodeStage(b, false)
}
func bytecodeStage(b []byte, dxil bool) (string, error) {
	if len(b) < 32 || string(b[:4]) != "DXBC" || uint64(binary.LittleEndian.Uint32(b[24:])) != uint64(len(b)) {
		return "", fmt.Errorf("invalid DXBC header")
	}
	n := int(binary.LittleEndian.Uint32(b[28:]))
	if n < 1 || n > (len(b)-32)/4 {
		return "", fmt.Errorf("invalid DXBC chunk table")
	}
	stage := ""
	tags := map[string]bool{}
	type extent struct{ start, end uint64 }
	extents := make([]extent, 0, n)
	for i := 0; i < n; i++ {
		off := uint64(binary.LittleEndian.Uint32(b[32+4*i:]))
		if off < uint64(32+4*n) || off+8 > uint64(len(b)) {
			return "", fmt.Errorf("invalid chunk offset")
		}
		size := uint64(binary.LittleEndian.Uint32(b[off+4:]))
		if off+8+size > uint64(len(b)) {
			return "", fmt.Errorf("invalid chunk length")
		}
		for _, previous := range extents {
			if off < previous.end && off+8+size > previous.start {
				return "", fmt.Errorf("overlapping DXBC chunks")
			}
		}
		extents = append(extents, extent{off, off + 8 + size})
		tag := string(b[off : off+4])
		for _, c := range []byte(tag) {
			if c < 32 || c > 126 {
				return "", fmt.Errorf("invalid DXBC chunk tag")
			}
		}
		if tags[tag] {
			return "", fmt.Errorf("duplicate DXBC chunk tag")
		}
		tags[tag] = true
		if tag != "SHDR" && tag != "SHEX" && !(dxil && tag == "DXIL") {
			continue
		}
		if stage != "" {
			return "", fmt.Errorf("multiple D3D11 shader code chunks")
		}
		if size < 8 {
			return "", fmt.Errorf("short shader chunk")
		}
		s := binary.LittleEndian.Uint32(b[off+8:]) >> 16
		names := []string{"ps", "vs", "gs", "hs", "ds", "cs"}
		if s >= uint32(len(names)) {
			return "", fmt.Errorf("unsupported shader stage")
		}
		stage = names[s]
	}
	if stage == "" {
		return "", fmt.Errorf("no D3D11 shader code")
	}
	return stage, nil
}

// BuildInventory creates an ordinary-stage task archive from content-addressed DXBC.
// Special stages are explicitly listed as uncovered, never silently reported ready.
func BuildInventory(root string) (Inventory, error) {
	inv := Inventory{Stages: map[string]int{}, MissingStagePairing: []string{}}
	paths, e := filepath.Glob(filepath.Join(root, "*.dxbc"))
	if e != nil {
		return inv, e
	}
	if len(paths) == 0 {
		return inv, fmt.Errorf("no DXBC files")
	}
	var lines []string
	for _, p := range paths {
		b, e := os.ReadFile(p)
		if e != nil {
			return inv, e
		}
		sum := sha256.Sum256(b)
		hash := hex.EncodeToString(sum[:])
		if filepath.Base(p) != hash+".dxbc" {
			return inv, fmt.Errorf("DXBC filename/content hash mismatch: %s", p)
		}
		stage, e := BytecodeStage(b)
		if e != nil {
			return inv, fmt.Errorf("%s: %w", p, e)
		}
		inv.Files++
		inv.Stages[stage]++
		switch stage {
		case "vs", "ps", "cs":
			lines = append(lines, stage+"="+hash)
		default:
			inv.MissingStagePairing = append(inv.MissingStagePairing, stage+"="+hash)
		}
	}
	sort.Strings(lines)
	if e = os.WriteFile(filepath.Join(root, "ordinary-stages.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0600); e != nil {
		return inv, e
	}
	b, e := json.MarshalIndent(inv, "", "  ")
	if e != nil {
		return inv, e
	}
	e = os.WriteFile(filepath.Join(root, "inventory.json"), b, 0600)
	return inv, e
}
