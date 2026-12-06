package shader

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerificationRepairFlow(t *testing.T) {
	for _, alwaysMiss := range []bool{false, true} {
		t.Run(fmt.Sprint("alwaysMiss=", alwaysMiss), func(t *testing.T) {
			dir := t.TempDir()
			cold := filepath.Join(dir, "cold", "mesa_shader_cache_sf", "driver", "RADV")
			os.MkdirAll(cold, 0700)
			identity := append([]byte("\x01driver\x00RADV\x00\x08"), make([]byte, 8)...)
			source := snapshotFixture(append(bytes.Clone(identity), []byte("original")...), 1)
			addition := snapshotFixture(append(bytes.Clone(identity), []byte("compiled during verification")...), 2)
			idx, data, e := MesaSnapshotFOZ([][]byte{source}, identity)
			if e != nil {
				t.Fatal(e)
			}
			os.WriteFile(filepath.Join(cold, "foz_cache_idx.foz"), idx, 0600)
			os.WriteFile(filepath.Join(cold, "foz_cache.foz"), data, 0600)
			warmCount, coldCount := 0, 0
			run := func(ctx context.Context, dir, tool, phase string, args []string) error {
				if e := ctx.Err(); e != nil {
					return e
				}
				if phase == "warm" {
					if e := resetVerificationWrites(dir); e != nil {
						return e
					}
					warmCount++
					if warmCount > 1 {
						p := filepath.Join(dir, "warm", "mesa_shader_cache_sf", "driver", "RADV", "hoyo_pairs_idx.foz")
						b, e := os.ReadFile(p)
						if e != nil || len(b) != 144 {
							return fmt.Errorf("repair missing before next verification")
						}
					}
					if warmCount == 1 || alwaysMiss {
						folder := filepath.Join(dir, "warm", "mesa_shader_cache_db", "part0")
						os.MkdirAll(folder, 0700)
						if e := os.WriteFile(filepath.Join(folder, "mesa_cache.db"), addition, 0600); e != nil {
							return e
						}
					}
				} else if phase == "cold" {
					coldCount++
				} else {
					return fmt.Errorf("unexpected phase")
				}
				miss := 0
				if phase == "warm" && (warmCount == 1 || alwaysMiss) {
					miss = 1
				}
				log := fmt.Sprintf("hits = 2, misses = %d\nRESULT total=1 failed=0\n", miss)
				return os.WriteFile(filepath.Join(dir, phase+"-"+args[0]+".log"), []byte(log), 0600)
			}
			e = verifyBatchesUsing(context.Background(), dir, "unused", 1, func(Progress) {}, run)
			if alwaysMiss {
				if e == nil || !strings.Contains(e.Error(), "三轮") {
					t.Fatal("accepted persistent misses", e)
				}
				if warmCount != 3 || coldCount != 2 {
					t.Fatal(warmCount, coldCount)
				}
			} else {
				if e != nil {
					t.Fatal(e)
				}
				if warmCount != 2 || coldCount != 1 {
					t.Fatal(warmCount, coldCount)
				}
			}
			if _, e := os.Stat(filepath.Join(dir, "ready.json")); !os.IsNotExist(e) {
				t.Fatal("verification must not publish")
			}
			b, e := os.ReadFile(filepath.Join(cold, "foz_cache.foz"))
			if e != nil || !bytes.Equal(b, data) {
				t.Fatal("cold source changed")
			}
		})
	}
}

func TestVerificationDoesNotPublishOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	dir := t.TempDir()
	cold := filepath.Join(dir, "cold")
	os.Mkdir(cold, 0700)
	os.WriteFile(filepath.Join(cold, "foz_cache.foz"), fozMagic, 0600)
	os.WriteFile(filepath.Join(cold, "foz_cache_idx.foz"), fozMagic, 0600)
	calls := 0
	run := func(context.Context, string, string, string, []string) error { calls++; cancel(); return ctx.Err() }
	err := verifyBatchesUsing(ctx, dir, "unused", 1, func(Progress) {}, run)
	if err != context.Canceled || calls != 1 {
		t.Fatal("did not stop on cancellation", err, calls)
	}
	if _, e := os.Stat(filepath.Join(dir, "ready.json")); !os.IsNotExist(e) {
		t.Fatal("published canceled task")
	}
}
