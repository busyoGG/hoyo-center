package shader

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var firstBuildGames = map[string]struct {
	Data, Parser string
	Extensions   []string
}{
	"hk4e":  {"YuanShen_Data", "GI", []string{".blk"}},
	"hkrpg": {"StarRail_Data", "SR", []string{".block"}},
	"nap":   {"ZenlessZoneZero_Data", "ZZZ", []string{".blk"}},
	"bh3":   {"BH3_Data", "BH3", []string{".wmv", ".unity3d", ".bundle", ".asb"}},
	"hyg":   {"PetitPlanet_Data", "HYG_CB1", []string{".blk"}},
}

// Search known asset directories only, never the whole disk or a Wine prefix.
func scanFirstBuildInputs(ctx context.Context, game, dir string) ([]firstBuildInput, error) {
	spec, ok := firstBuildGames[game]
	if !ok {
		return nil, fmt.Errorf("不支持的游戏")
	}
	data := filepath.Join(dir, spec.Data)
	if game == "hk4e" {
		if _, e := os.Stat(data); os.IsNotExist(e) {
			data = filepath.Join(dir, "GenshinImpact_Data")
		}
	}
	var result []firstBuildInput
	for _, name := range []string{"StreamingAssets", "Persistent"} {
		root := filepath.Join(data, name)
		if _, e := os.Stat(root); os.IsNotExist(e) {
			continue
		} else if e != nil {
			return nil, e
		}
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e := ctx.Err(); e != nil {
				return e
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("游戏资源包含软链接，未自动跟随：%s", path)
			}
			if entry.IsDir() {
				return nil
			}
			extension := strings.ToLower(filepath.Ext(entry.Name()))
			match := false
			for _, ext := range spec.Extensions {
				if extension == ext {
					match = true
					break
				}
			}
			if !match {
				return nil
			}
			info, e := entry.Info()
			if e != nil {
				return e
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("游戏资源不是普通文件：%s", path)
			}
			if strings.ContainsRune(path, 10) || strings.ContainsRune(path, 13) {
				return fmt.Errorf("游戏资源路径包含换行")
			}
			result = append(result, firstBuildInput{Path: path, Size: info.Size(), Modified: info.ModTime().UnixNano()})
			if len(result) > 20000 {
				return fmt.Errorf("资源数量超过自动提取上限")
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("未在 %s 找到可识别的游戏资源", data)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result, nil
}
