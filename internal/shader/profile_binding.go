package shader

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/busyoGG/hoyo-center/internal/launch"
)

// ProfileBinding is a receipt of explicit consent for one immutable profile
// configuration. It is not itself proof that a cache is still usable.
// Do not create it automatically when loading a historical prewarm result.
type ProfileBinding struct {
	ProfileID     string `json:"profile_id"`
	Game          string `json:"game"`
	ProfileSHA256 string `json:"profile_sha256"`
	LibraryKey    string `json:"library_key"`
}

func profileFingerprint(p launch.Profile) (string, error) {
	if p.ID == "" || p.Game == "" || p.Method.Kind != "compatibility" || p.Method.Runner != launch.Proton {
		return "", fmt.Errorf("预热启用需要明确的 Proton 游戏启动方案")
	}
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// BindProfile records consent only; callers must validate current tool/driver,
// archive, installed copies and final environment before using it at launch.
func BindProfile(p launch.Profile, current Identity) (ProfileBinding, error) {
	fingerprint, err := profileFingerprint(p)
	if err != nil {
		return ProfileBinding{}, err
	}
	if p.Game != current.Game || (p.Game == "nap" && current.Backend != D3D11Backend) {
		return ProfileBinding{}, fmt.Errorf("当前游戏尚无匹配的预热后端")
	}
	if err := CheckProfileAPI(p, current); err != nil {
		return ProfileBinding{}, err
	}
	return ProfileBinding{ProfileID: p.ID, Game: p.Game, ProfileSHA256: fingerprint, LibraryKey: Key(current)}, nil
}

func (b ProfileBinding) Check(p launch.Profile, current Identity) error {
	expected, err := BindProfile(p, current)
	if err != nil {
		return err
	}
	if b != expected {
		return fmt.Errorf("启动方案或预热库身份已变化，请检查并重新确认启用")
	}
	return nil
}

// PrepareBoundLaunchSnapshot fails closed when a receipt belongs to another
// profile. Disabled launches do not inspect a stale binding or any cache files.
func PrepareBoundLaunchSnapshot(snapshot launch.Snapshot, enabled bool, binding ProfileBinding, installed Installation, dir, root string, current Identity) (launch.Snapshot, error) {
	if enabled {
		if err := binding.Check(snapshot.Profile, current); err != nil {
			return launch.Snapshot{}, err
		}
	}
	return PrepareLaunchSnapshot(snapshot, enabled, installed, dir, root, current)
}
