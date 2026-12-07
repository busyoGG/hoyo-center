package desktop

import (
	"errors"
	"fmt"

	photos "github.com/busyoGG/hoyo-center/internal/screenshots"
)

// confirm is called only when an existing destination requires consent.
func saveScreenshot(source, target string, confirm func() bool) (bool, error) {
	err := photos.SaveAs(source, target, false)
	if errors.Is(err, photos.ErrExists) {
		if !confirm() {
			return false, nil
		}
		err = photos.SaveAs(source, target, true)
	}
	return err == nil, err
}

// No permanent-delete fallback: failure to trash leaves the file alone.
func deleteScreenshot(path string, confirm func() bool, trash func(string) error) (bool, error) {
	if !confirm() {
		return false, nil
	}
	if err := trash(path); err != nil {
		return false, fmt.Errorf("无法移入回收站，未执行永久删除：%w", err)
	}
	return true, nil
}
