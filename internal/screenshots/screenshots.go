// Package screenshots reads game photo folders without modifying their contents.
package screenshots

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type File struct {
	Path, Name string
	Size       int64
	Modified   time.Time
}
type Settings map[string]string

func Load(path string) (Settings, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Settings{}, nil
	}
	if err != nil {
		return nil, err
	}
	var s Settings
	err = json.Unmarshal(b, &s)
	if s == nil {
		s = Settings{}
	}
	return s, err
}
func SetDirectory(path, game, dir string) error {
	s, err := Load(path)
	if err != nil {
		return err
	}
	if dir == "" {
		delete(s, game)
	} else {
		dir, err = filepath.Abs(dir)
		if err != nil {
			return err
		}
		s[game] = dir
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".screenshots-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Resolve only accepts existing, conventional photo folders. No guessed directory
// is created; games with no known folder fall back to manual selection.
func Resolve(game, install string, settings Settings) (dir string, manual bool, err error) {
	if dir = settings[game]; dir != "" {
		return dir, true, nil
	}
	if install == "" {
		return "", false, nil
	}
	names := []string{"ScreenShot", "ScreenShots", "Screenshots", "Screenshot", "screenshots"}
	for _, name := range names {
		p := filepath.Join(install, name)
		st, e := os.Stat(p)
		if e == nil && st.IsDir() {
			return p, false, nil
		}
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return "", false, e
		}
	}
	return "", false, nil
}
func Supported(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".bmp", ".gif":
		return true
	}
	return false
}
func List(dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	files := []File{}
	for _, e := range entries {
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 || !Supported(e.Name()) {
			continue
		}
		st, err := e.Info()
		if err != nil {
			return nil, err
		}
		if !st.Mode().IsRegular() {
			continue
		}
		files = append(files, File{filepath.Join(dir, e.Name()), e.Name(), st.Size(), st.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].Modified.Equal(files[j].Modified) {
			return files[i].Name < files[j].Name
		}
		return files[i].Modified.After(files[j].Modified)
	})
	return files, nil
}
func PNG(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = png.Encode(&b, img)
	return b.Bytes(), err
}

var ErrExists = errors.New("目标文件已存在")

func SaveAs(source, destination string, overwrite bool) error {
	from, err := os.Open(source)
	if err != nil {
		return err
	}
	defer from.Close()
	st, err := from.Stat()
	if err != nil {
		return err
	}
	if dst, e := os.Stat(destination); e == nil {
		if os.SameFile(st, dst) {
			return fmt.Errorf("不能覆盖原截图")
		}
		if !overwrite {
			return ErrExists
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	temp, err := os.CreateTemp(filepath.Dir(destination), ".hoyo-screenshot-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = io.Copy(temp, from)
	if err != nil {
		temp.Close()
		return err
	}
	if err = temp.Close(); err != nil {
		return err
	}
	if overwrite {
		return os.Rename(temp.Name(), destination)
	}
	// Hard-link publishing is atomic and never overwrites a file created after
	// the user chose a previously unused name.
	return os.Link(temp.Name(), destination)
}
