package shader

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// CheckPublished is read-only: a stale library is never deleted or marked ready again.
func CheckPublished(dir string, current Identity) (Result, error) {
	var result Result
	b, e := os.ReadFile(filepath.Join(dir, "ready.json"))
	if e != nil {
		return result, e
	}
	if e = json.Unmarshal(b, &result); e != nil {
		return result, e
	}
	if result.State != "ready" || result.Key != Key(result.Identity) {
		return result, fmt.Errorf("缓存尚未通过验收或身份记录无效")
	}
	if Key(result.Identity) != Key(current) {
		return result, fmt.Errorf("游戏版本、归档、兼容工具或驱动已变化，请重建预热库")
	}
	if e = ValidateLibrary(dir, result.LibraryFiles); e != nil {
		return result, e
	}
	result.Directory = dir
	return result, nil
}

// CheckCurrent recomputes the source/tool/driver identity and immutable-library hashes.
func CheckCurrent(ctx context.Context, dir string, o Options) (Result, error) {
	driver, e := DriverIdentity(ctx)
	if e != nil {
		return Result{}, e
	}
	o.Driver = driver
	_, identity, _, _, e := normalize(o)
	if e != nil {
		return Result{}, e
	}
	return CheckPublished(dir, identity)
}
