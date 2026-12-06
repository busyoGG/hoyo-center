package launch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type ProfileStore struct {
	Version  uint32            `json:"version"`
	Profiles []Profile         `json:"profiles"`
	Defaults map[string]string `json:"defaults"`
}

func LoadProfiles(path string) (ProfileStore, error) {
	s := ProfileStore{1, []Profile{}, map[string]string{}}
	e := readJSON(path, &s)
	if os.IsNotExist(e) {
		return s, nil
	}
	if e != nil {
		return s, e
	}
	if s.Version != 1 {
		return s, fmt.Errorf("启动方案格式版本不支持")
	}
	if s.Defaults == nil {
		s.Defaults = map[string]string{}
	}
	return s, nil
}
func (s ProfileStore) ForGame(code string) []Profile {
	out := []Profile{}
	for _, p := range s.Profiles {
		if p.Game == code {
			out = append(out, p)
		}
	}
	return out
}
func (s ProfileStore) DefaultFor(code string) *Profile {
	for _, p := range s.Profiles {
		if p.Game == code && p.ID == s.Defaults[code] {
			return &p
		}
	}
	for _, p := range s.Profiles {
		if p.Game == code {
			return &p
		}
	}
	return nil
}
func (s *ProfileStore) Put(p Profile) error {
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("请填写方案名称")
	}
	if e := validGame(p.Game); e != nil {
		return e
	}
	if p.ID == "" {
		return fmt.Errorf("方案 ID 为空")
	}
	if s.Defaults == nil {
		s.Defaults = map[string]string{}
	}
	if _, ok := s.Defaults[p.Game]; !ok {
		s.Defaults[p.Game] = p.ID
	}
	for i, x := range s.Profiles {
		if x.ID == p.ID {
			s.Profiles[i] = p
			return nil
		}
	}
	s.Profiles = append(s.Profiles, p)
	return nil
}
func (s *ProfileStore) Remove(id string) {
	p := s.Profiles[:0]
	for _, v := range s.Profiles {
		if v.ID != id {
			p = append(p, v)
		}
	}
	s.Profiles = p
	for k, v := range s.Defaults {
		if v == id {
			delete(s.Defaults, k)
		}
	}
}
func (s ProfileStore) Save(path string) error { return privateJSON(path, s) }

// Paths allows tests and portable instances to avoid all real XDG data.
type Paths struct {
	Profiles   string
	State      string
	Executable string
}
type Manager struct {
	Root   string
	paths  Paths
	system serviceManager
	// PrepareSnapshot is configured once before this manager is used. A failure
	// aborts before writing a session or starting a service.
	PrepareSnapshot func(Snapshot) (Snapshot, error)
}

// New's root is the application's data directory, NOT the launch profile directory.
// Launch profiles and session state retain the original XDG locations.
func New(root string) (*Manager, error) {
	return NewWithPaths(root, Paths{Profiles: ProfilePath(), State: StateDir()})
}
func NewWithPaths(root string, p Paths) (*Manager, error) {
	if !filepath.IsAbs(root) {
		return nil, fmt.Errorf("数据目录必须使用绝对路径")
	}
	if p.Profiles == "" || p.State == "" {
		return nil, fmt.Errorf("缺少启动存储路径")
	}
	if _, e := LoadProfiles(p.Profiles); e != nil {
		return nil, e
	}
	if p.Executable == "" {
		var e error
		p.Executable, e = os.Executable()
		if e != nil {
			return nil, e
		}
	}
	return &Manager{Root: filepath.Clean(root), paths: p, system: systemd{}}, nil
}
func (m *Manager) Profiles(code string) ([]Profile, error) {
	if e := validGame(code); e != nil {
		return nil, e
	}
	s, e := LoadProfiles(m.paths.Profiles)
	return s.ForGame(code), e
}
func (m *Manager) DefaultProfile(code string) (*Profile, error) {
	if e := validGame(code); e != nil {
		return nil, e
	}
	s, e := LoadProfiles(m.paths.Profiles)
	return s.DefaultFor(code), e
}
func (m *Manager) changeStore(fn func(*ProfileStore) error) error {
	unlock, e := lockFile(m.paths.Profiles + ".lock")
	if e != nil {
		return e
	}
	defer unlock()
	s, e := LoadProfiles(m.paths.Profiles)
	if e != nil {
		return e
	}
	if e = fn(&s); e != nil {
		return e
	}
	return s.Save(m.paths.Profiles)
}
func (m *Manager) SaveProfile(p Profile) error {
	return m.changeStore(func(s *ProfileStore) error { return s.Put(p) })
}
func (m *Manager) DeleteProfile(id string) error {
	return m.changeStore(func(s *ProfileStore) error { s.Remove(id); return nil })
}
func (m *Manager) SetDefault(code, id string) error {
	return m.changeStore(func(s *ProfileStore) error {
		for _, p := range s.Profiles {
			if p.Game == code && p.ID == id {
				s.Defaults[code] = id
				return nil
			}
		}
		return fmt.Errorf("方案不属于当前游戏")
	})
}
func (m *Manager) sessionRoot() string { return filepath.Join(m.paths.State, "sessions") }
func (m *Manager) reserve(code string) (func(), error) {
	if e := validGame(code); e != nil {
		return nil, e
	}
	return lockFile(filepath.Join(m.paths.State, "locks", code+".lock"))
}
