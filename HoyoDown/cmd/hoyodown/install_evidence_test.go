package main

import (
	"crypto/md5"
	"fmt"
	"os"
	"testing"
)

func TestInstallEvidenceInspect(t *testing.T) {
	for _, cat := range []string{"game", "zh-cn", "en-us", "ja-jp", "ko-kr"} {
		b, e := os.ReadFile("/tmp/install-manifest-" + cat + ".zst")
		if e != nil {
			t.Skip(e)
		}
		d, e := zstdDecompress(b, 0)
		if e != nil {
			t.Fatal(e)
		}
		a, e := parseManifestProto(d)
		if e != nil {
			t.Fatal(e)
		}
		fmt.Printf("%s compressed=%d decoded=%d md5=%x files=%d\n", cat, len(b), len(d), md5.Sum(d), len(a))
		for _, p := range a {
			if cat == "game" && (p.Name == "config.ini" || len(p.Name) < 50) {
				fmt.Printf("%s %d %s type=%d\n", p.Name, p.Size, p.Hash, p.Type)
			}
		}
	}
}
