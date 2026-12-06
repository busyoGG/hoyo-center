package shader

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/busyoGG/hoyo-center/internal/launch"
)

// Activation records explicit opt-in, not cache validity. Always recompute the
// selected profile's identity and validate copies before preparing a launch.
type Activation struct {
	Version      int               `json:"version"`
	Binding      ProfileBinding    `json:"binding"`
	Installation Installation      `json:"installation"`
	Directory    string            `json:"directory"`
	WritableRoot string            `json:"writable_root"`
	Inputs       *ActivationInputs `json:"inputs,omitempty"`
}

func activationPath(root, profileID string) (string, error) {
	if profileID == "" || !filepath.IsAbs(root) || filepath.Clean(root) != root || root == string(filepath.Separator) {
		return "", fmt.Errorf("无效启用记录位置或方案ID")
	}
	sum := sha256.Sum256([]byte(profileID))
	return filepath.Join(root, hex.EncodeToString(sum[:])+".json"), nil
}

func checkActivationParents(root string) error {
	for p := root; p != filepath.Dir(p); p = filepath.Dir(p) {
		st, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("启用记录父目录不是普通目录")
		}
	}
	return nil
}

// SaveActivation must only be called after explicit opt-in for snapshot.Profile.
// It will not replace another activation, launch anything or modify a profile.
func SaveActivation(root string, snapshot launch.Snapshot, installed Installation, dir, writableRoot string, current Identity, inputs ...ActivationInputs) (Activation, error) {
	var a Activation
	path, err := activationPath(root, snapshot.Profile.ID)
	if err != nil {
		return a, err
	}
	binding, err := BindProfile(snapshot.Profile, current)
	if err != nil {
		return a, err
	}
	if _, err = PrepareBoundLaunchSnapshot(snapshot, true, binding, installed, dir, writableRoot, current); err != nil {
		return a, err
	}
	if err = directoryWithoutLinks(root); err != nil {
		return a, err
	}
	a = Activation{Version: 1, Binding: binding, Installation: installed, Directory: dir, WritableRoot: writableRoot}
	if len(inputs) > 1 {
		return Activation{}, fmt.Errorf("预热输入记录重复")
	}
	if len(inputs) == 1 {
		in := inputs[0]
		if !filepath.IsAbs(in.Archive) || !filepath.IsAbs(in.Probe) {
			return Activation{}, fmt.Errorf("预热输入需要绝对路径")
		}
		_, id, _, _, e := normalize(Options{Game: current.Game, GameVersion: current.GameVersion, Tool: snapshot.Profile.Method.Tool, Driver: current.Driver, Archive: in.Archive, Probe: in.Probe})
		if e != nil {
			return Activation{}, e
		}
		if Key(id) != Key(current) {
			return Activation{}, fmt.Errorf("启用输入身份不匹配")
		}
		a.Inputs = &in
	}
	// Do not persist the full effective environment: it can contain secrets and
	// changes across launches. Receipt validation only needs name/files/hashes.
	a.Installation.Plan.Environment = nil
	b, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return Activation{}, err
	}
	tmp, err := os.CreateTemp(root, ".activation-*")
	if err != nil {
		return Activation{}, err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(b); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Link(tmp.Name(), path)
	} // atomic, no replacement
	if err != nil {
		return Activation{}, err
	}
	return a, nil
}

// LoadActivation only reads opt-in state. It never repairs or enables anything.
func LoadActivation(root, profileID string) (Activation, error) {
	var a Activation
	path, err := activationPath(root, profileID)
	if err != nil {
		return a, err
	}
	if err = checkActivationParents(root); err != nil {
		return a, err
	}
	st, err := os.Lstat(path)
	if err != nil {
		return a, err
	}
	if !st.Mode().IsRegular() || st.Size() > 4*1024*1024 {
		return a, fmt.Errorf("启用记录文件类型或大小无效")
	}
	f, err := os.Open(path)
	if err != nil {
		return a, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return a, err
	}
	if !os.SameFile(st, opened) {
		return a, fmt.Errorf("读取期间启用记录已变化")
	}
	b, err := io.ReadAll(io.LimitReader(f, 4*1024*1024+1))
	if err != nil {
		return a, err
	}
	if len(b) > 4*1024*1024 {
		return a, fmt.Errorf("启用记录过大")
	}
	if err = json.Unmarshal(b, &a); err != nil {
		return Activation{}, err
	}
	if a.Version != 1 || a.Binding.ProfileID != profileID {
		return Activation{}, fmt.Errorf("启用记录版本或方案不匹配")
	}
	return a, nil
}

// RevokeActivation disables future use by removing only the activation record.
// Mapped copies are intentionally retained; cleanup is a separate opt-in action.
func RevokeActivation(root, profileID string) error {
	if _, err := LoadActivation(root, profileID); err != nil {
		return err
	}
	path, err := activationPath(root, profileID)
	if err != nil {
		return err
	}
	return os.Remove(path)
}
