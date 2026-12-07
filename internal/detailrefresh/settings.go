// Package detailrefresh stores opt-in per-game refresh preferences, never credentials.
package detailrefresh

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Game struct {
	Enabled bool
	Minutes int
}
type Settings struct{ Games map[string]Game }

func ValidCode(code string) bool {
	switch code {
	case "hk4e", "hkrpg", "nap", "bh3", "hyg":
		return true
	}
	return false
}
func Defaults() Settings {
	s := Settings{Games: map[string]Game{}}
	for _, c := range []string{"hk4e", "hkrpg", "nap", "bh3", "hyg"} {
		s.Games[c] = Game{Minutes: 30}
	}
	return s
}
func Validate(g Game) error {
	if g.Minutes < 5 || g.Minutes > 1440 {
		return fmt.Errorf("刷新间隔请输入 5～1440 的整数分钟")
	}
	return nil
}
func Load(path string) (Settings, error) {
	s := Defaults()
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return s, nil
	}
	if e != nil {
		return s, e
	}
	if e = json.Unmarshal(b, &s); e != nil {
		return Defaults(), e
	}
	if s.Games == nil {
		return Defaults(), fmt.Errorf("定时刷新配置为空")
	}
	for c, g := range Defaults().Games {
		if _, ok := s.Games[c]; !ok {
			s.Games[c] = g
		}
	}
	for c, g := range s.Games {
		if !ValidCode(c) || Validate(g) != nil {
			return Defaults(), fmt.Errorf("定时刷新设置无效")
		}
	}
	return s, nil
}
func Save(path string, s Settings) error {
	for c, g := range s.Games {
		if !ValidCode(c) {
			return fmt.Errorf("未知游戏")
		}
		if e := Validate(g); e != nil {
			return e
		}
	}
	b, e := json.MarshalIndent(s, "", "  ")
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".detail-refresh-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
