package shader

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func preserveTaskArchive(ctx context.Context, o Options, id Identity, dir, archiveDir string, lines []string, files map[string]string) error {
	if id.Backend == D3D11Backend {
		if e := copyFile(filepath.Join(o.Archive, "backend.json"), filepath.Join(dir, "backend.json")); e != nil {
			return e
		}
		if e := copyFile(filepath.Join(o.Archive, "backend.json"), filepath.Join(archiveDir, "backend.json")); e != nil {
			return e
		}
	}
	codeDir := archiveDir
	listName := "pre-raster-chains.txt"
	if id.Backend == graphicsBackend {
		codeDir = filepath.Join(archiveDir, "dxbc")
		listName = "graphics.txt"
		if e := os.MkdirAll(codeDir, 0700); e != nil {
			return e
		}
		for _, name := range []string{"graphics.json", "graphics.txt"} {
			blob, e := os.ReadFile(filepath.Join(o.Archive, name))
			if e != nil {
				return e
			}
			for _, target := range []string{filepath.Join(dir, name), filepath.Join(archiveDir, name)} {
				if e = os.WriteFile(target, blob, 0600); e != nil {
					return e
				}
			}
		}
	} else if id.Backend == computeBackend {
		codeDir = filepath.Join(archiveDir, "dxbc")
		listName = "list.txt"
		if e := os.MkdirAll(codeDir, 0700); e != nil {
			return e
		}
		if e := copyFile(filepath.Join(o.Archive, "roots.json"), filepath.Join(dir, "roots.json")); e != nil {
			return e
		}
		blob, e := os.ReadFile(filepath.Join(o.Archive, "roots.json"))
		if e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(archiveDir, "roots.json"), blob, 0600); e != nil {
			return e
		}
	}
	for hash, src := range files {
		if e := ctx.Err(); e != nil {
			return e
		}
		dst := filepath.Join(codeDir, hash+".dxbc")
		if id.Backend == graphicsBackend {
			dst = filepath.Join(codeDir, hash+filepath.Ext(src))
		}
		if actual, e := digest(dst); e == nil && actual == hash {
			continue
		}
		if _, e := os.Stat(dst); e == nil {
			return fmt.Errorf("已有归档内容不匹配：%s", dst)
		}
		if e := copyFile(src, dst); e != nil {
			return e
		}
	}
	list := []byte(strings.Join(lines, string(rune(10))) + string(rune(10)))
	if e := os.WriteFile(filepath.Join(archiveDir, listName), list, 0600); e != nil {
		return e
	}
	if id.Backend == computeBackend {
		return os.WriteFile(filepath.Join(dir, "list.txt"), list, 0600)
	}
	return nil
}
