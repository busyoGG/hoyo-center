package shader

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Explicit local evidence only. No driver, Wine or writes to the supplied run.
func TestLocalRepairSnapshotEvidence(t *testing.T) {
	source := os.Getenv("HOYO_TEST_MESA_RUN")
	if source == "" {
		t.Skip("local task evidence not supplied")
	}
	dir := t.TempDir()
	paths, err := filepath.Glob(filepath.Join(source, "verification-evidence-1", "*.log.json"))
	if err != nil {
		t.Fatal(err)
	}
	var imported map[string]VerificationBatchEvidence
	if os.Getenv("HOYO_TEST_MESA_RESUME_IMPORT") == "1" {
		rows, e := loadResumeRepairEvidence(context.Background(), source, 13468)
		if e != nil {
			t.Fatal(e)
		}
		imported = map[string]VerificationBatchEvidence{}
		for _, row := range rows {
			imported[row.Log] = row
		}
	}
	var groups []VerificationBatchEvidence
	count := 0
	for _, path := range paths {
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		var group VerificationBatchEvidence
		if e = json.Unmarshal(b, &group); e != nil {
			t.Fatal(e)
		}
		if imported != nil {
			row, ok := imported[group.Log]
			if !ok {
				t.Fatal("batch absent from recovered reports")
			}
			group = row
		}
		if len(group.SnapshotFiles) == 0 {
			continue
		}
		if e = validateSnapshotEvidence(source, group.SnapshotFiles); e != nil {
			t.Fatal(e)
		}
		target := filepath.Join(dir, "verification-evidence-1")
		if e = os.MkdirAll(target, 0700); e != nil {
			t.Fatal(e)
		}
		var copied []string
		for _, item := range group.SnapshotFiles {
			blob, e := readRepairFile(item.Path, 64*1024*1024)
			if e != nil {
				t.Fatal(e)
			}
			out := filepath.Join(target, filepath.Base(item.Path))
			if e = os.WriteFile(out, blob, 0600); e != nil {
				t.Fatal(e)
			}
			copied = append(copied, out)
		}
		group.SnapshotFiles, e = snapshotEvidence(dir, copied)
		if e != nil {
			t.Fatal(e)
		}
		groups = append(groups, group)
		count++
		if count == 4 && os.Getenv("HOYO_TEST_MESA_ALL") != "1" {
			break
		}
	}
	if count == 0 {
		t.Fatal("no actual snapshot groups")
	}
	hashes, e := LibraryHashes(source)
	if e != nil {
		t.Fatal(e)
	}
	before := 0
	for rel := range hashes {
		from := filepath.Join(source, "warm", rel)
		blob, e := readRepairFile(from, 64*1024*1024)
		if e != nil {
			t.Fatal(e)
		}
		out := filepath.Join(dir, "warm", rel)
		if e = os.MkdirAll(filepath.Dir(out), 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(out, blob, 0600); e != nil {
			t.Fatal(e)
		}
		if filepath.Base(rel) == "hoyo_pairs_idx.foz" {
			before += (len(blob) - 16) / 64
		}
	}
	if e = applyRepairSnapshots(context.Background(), dir, groups); e != nil {
		t.Fatal(e)
	}
	after := 0
	for rel, want := range hashes {
		got, e := digest(filepath.Join(source, "warm", rel))
		if e != nil || got != want {
			t.Fatal("source library changed", rel, e)
		}
		if filepath.Base(rel) == "hoyo_pairs_idx.foz" {
			blob, e := os.ReadFile(filepath.Join(dir, "warm", rel))
			if e != nil {
				t.Fatal(e)
			}
			after += (len(blob) - 16) / 64
		}
	}
	if imported != nil && os.Getenv("HOYO_TEST_MESA_ALL") == "1" && (count != 330 || after-before != 727) {
		t.Fatalf("historical fixture changed: got %d groups and %d keys; re-audit before accepting", count, after-before)
	}
	if after <= before {
		t.Fatal("real missing keys were not added", before, after)
	}
	t.Logf("actual repair entry: %d snapshot groups, %d added keys; source unchanged; no driver executed", count, after-before)
}
