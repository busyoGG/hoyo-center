package shader

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func mesaPayloadIdentity(payload []byte) ([]byte, error) {
	if len(payload) < 1 || payload[0] != 1 {
		return nil, fmt.Errorf("unsupported Mesa identity")
	}
	end := 1
	for i := 0; i < 2; i++ {
		if end >= len(payload) {
			return nil, fmt.Errorf("truncated identity")
		}
		n := bytes.IndexByte(payload[end:], 0)
		if n <= 0 {
			return nil, fmt.Errorf("invalid driver string")
		}
		end += n + 1
	}
	if len(payload) < end+9 {
		return nil, fmt.Errorf("truncated identity flags")
	}
	return payload[:end+9], nil
}
func readRepairFile(path string, limit int64) ([]byte, error) {
	st, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > limit {
		return nil, fmt.Errorf("unsafe repair input")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(st, opened) {
		return nil, fmt.Errorf("repair input replaced")
	}
	blob, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil {
		return nil, e
	}
	if int64(len(blob)) != st.Size() {
		return nil, fmt.Errorf("repair input changed")
	}
	return blob, nil
}

// Called only after a new round's warm directory is prepared, before any
// verification process starts. Immutable libraries stay unchanged within a round.
func applyRepairSnapshots(ctx context.Context, dir string, groups []VerificationBatchEvidence) error {
	if _, e := os.Lstat(filepath.Join(dir, "ready.json")); !os.IsNotExist(e) {
		return fmt.Errorf("cannot repair published/unknown task")
	}
	hashes, e := LibraryHashes(dir)
	if e != nil {
		return e
	}
	snapshots := map[string][][]byte{}
	var total int
	for _, group := range groups {
		if e = ctx.Err(); e != nil {
			return e
		}
		if e = validateSnapshotEvidence(dir, group.SnapshotFiles); e != nil {
			return e
		}
		for _, item := range group.SnapshotFiles {
			blob, e := readRepairFile(item.Path, 64*1024*1024)
			if e != nil {
				return e
			}
			if int64(len(blob)) != item.Bytes || fmt.Sprintf("%x", sha256.Sum256(blob)) != item.SHA256 {
				return fmt.Errorf("snapshot changed before merge")
			}
			total += len(blob)
			if total > 64*1024*1024 {
				return fmt.Errorf("repair snapshots exceed 64 MiB")
			}
			if len(blob) == 20 {
				continue
			}
			if len(blob) < 60 {
				return fmt.Errorf("invalid repair snapshot")
			}
			size := uint64(binary.LittleEndian.Uint32(blob[56:60]))
			if size > uint64(len(blob)-60) {
				return fmt.Errorf("truncated repair payload")
			}
			identity, e := mesaPayloadIdentity(blob[60 : 60+int(size)])
			if e != nil {
				return e
			}
			// Validate every entry before selecting its matching source library.
			if _, _, e = MesaSnapshotFOZ([][]byte{blob}, identity); e != nil {
				return e
			}
			snapshots[string(identity)] = append(snapshots[string(identity)], blob)
		}
	}
	matched := map[string]bool{}
	for rel := range hashes {
		if filepath.Base(rel) != "hoyo_pairs_idx.foz" {
			continue
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		indexPath := filepath.Join(dir, "warm", rel)
		dataPath := filepath.Join(filepath.Dir(indexPath), "hoyo_pairs.foz")
		idx, e := readRepairFile(indexPath, 64*1024*1024)
		if e != nil {
			return e
		}
		data, e := readRepairFile(dataPath, 64*1024*1024)
		if e != nil {
			return e
		}
		if len(idx) == 16 {
			continue
		}
		if len(idx) < 80 {
			return fmt.Errorf("invalid repair source index")
		}
		off := binary.LittleEndian.Uint64(idx[72:80])
		if off > uint64(len(data)) || uint64(len(data))-off < 16 {
			return fmt.Errorf("invalid repair source reference")
		}
		n := uint64(binary.LittleEndian.Uint32(data[int(off):]))
		if n > uint64(len(data))-off-16 {
			return fmt.Errorf("invalid repair source bounds")
		}
		identity, e := mesaPayloadIdentity(data[int(off)+16 : int(off)+16+int(n)])
		if e != nil {
			return e
		}
		additions := snapshots[string(identity)]
		if len(additions) == 0 {
			continue
		}
		newIdx, newData, e := MergeMesaSnapshots(idx, data, additions, identity)
		if e != nil {
			return e
		}
		// Only newly prepared task copies are replaced. Any partial failure stops
		// the task and cannot publish; the next attempt recreates warm from cold.
		for path, blob := range map[string][]byte{indexPath: newIdx, dataPath: newData} {
			f, e := os.CreateTemp(filepath.Dir(path), "repair-*")
			if e != nil {
				return e
			}
			name := f.Name()
			_, e = f.Write(blob)
			closeErr := f.Close()
			if e != nil {
				os.Remove(name)
				return e
			}
			if closeErr != nil {
				os.Remove(name)
				return closeErr
			}
			if e = os.Rename(name, path); e != nil {
				os.Remove(name)
				return e
			}
		}
		matched[string(identity)] = true
	}
	for key := range snapshots {
		if !matched[key] {
			return fmt.Errorf("snapshot has no compatible source library")
		}
	}
	return nil
}
