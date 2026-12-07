package screenshots

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func imageFile(t *testing.T, path string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 24, 16))
	img.Set(4, 5, color.RGBA{12, 180, 160, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func TestDirectoriesAndIsolation(t *testing.T) {
	for _, tc := range []struct{ game, name string }{{"hk4e", "ScreenShot"}, {"hkrpg", "ScreenShots"}, {"nap", "ScreenShot"}, {"bh3", "ScreenShot"}, {"hyg", "Screenshots"}} {
		t.Run(tc.game, func(t *testing.T) {
			root := t.TempDir()
			p := filepath.Join(root, tc.name)
			os.Mkdir(p, 0700)
			got, manual, err := Resolve(tc.game, root, nil)
			if err != nil || manual || got != p {
				t.Fatalf("%q %v %v", got, manual, err)
			}
		})
	}
	root := t.TempDir()
	config := filepath.Join(root, "config", "screenshots.json")
	custom := filepath.Join(root, "custom")
	os.Mkdir(custom, 0700)
	if err := SetDirectory(config, "hk4e", custom); err != nil {
		t.Fatal(err)
	}
	if err := SetDirectory(config, "nap", filepath.Join(root, "other")); err != nil {
		t.Fatal(err)
	}
	s, err := Load(config)
	if err != nil {
		t.Fatal(err)
	}
	if s["hk4e"] != custom || s["nap"] == s["hk4e"] {
		t.Fatal(s)
	}
	dir, manual, err := Resolve("hk4e", root, s)
	if err != nil || !manual || dir != custom {
		t.Fatal(dir, manual, err)
	}
	if err := SetDirectory(config, "hk4e", ""); err != nil {
		t.Fatal(err)
	}
	s, _ = Load(config)
	if s["hk4e"] != "" || s["nap"] == "" {
		t.Fatal(s)
	}
	dir, _, err = Resolve("hyg", root, nil)
	if err != nil || dir != "" {
		t.Fatal(dir, err)
	}
}
func TestListEmptyMissingUnreadableAndSorting(t *testing.T) {
	root := t.TempDir()
	files, err := List(root)
	if err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
	if _, err = List(filepath.Join(root, "absent")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	a := filepath.Join(root, "a.PNG")
	b := filepath.Join(root, "b.jpg")
	imageFile(t, a)
	imageFile(t, b)
	os.Chtimes(a, time.Unix(100, 0), time.Unix(100, 0))
	os.Chtimes(b, time.Unix(200, 0), time.Unix(200, 0))
	os.WriteFile(filepath.Join(root, "notes.txt"), []byte("not an image"), 0600)
	os.Mkdir(filepath.Join(root, "sub.png"), 0700)
	os.Symlink(a, filepath.Join(root, "link.png"))
	files, err = List(root)
	if err != nil || len(files) != 2 || files[0].Path != b {
		t.Fatal(files, err)
	}
	os.Chmod(root, 0000)
	defer os.Chmod(root, 0700)
	if _, err = List(root); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected permission error: %v", err)
	}
}
func TestCopyAndSave(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "original.png")
	before := imageFile(t, source)
	copied, err := PNG(source)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(copied))
	if err != nil || img.Bounds().Dx() != 24 {
		t.Fatal(err)
	}
	target := filepath.Join(root, "copy.png")
	if err = SaveAs(source, target, false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(target)
	if !bytes.Equal(b, before) {
		t.Fatal("copy changed image bytes")
	}
	if err = SaveAs(source, target, false); !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	os.WriteFile(target, []byte("previous"), 0600)
	if err = SaveAs(source, target, true); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(target)
	if !bytes.Equal(b, before) {
		t.Fatal("overwrite changed bytes")
	}
	if err = SaveAs(source, source, true); err == nil {
		t.Fatal("overwrote original")
	}
	original, _ := os.ReadFile(source)
	if !bytes.Equal(original, before) {
		t.Fatal("source modified")
	}
}
