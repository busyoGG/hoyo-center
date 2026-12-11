package shader

import (
	"context"
	"fmt"
	"os"

	"github.com/busyoGG/hoyo-center/internal/launch"
)

// ActivationInputs are reproducible source locations, not saved launch env.
type ActivationInputs struct {
	Archive string `json:"archive"`
	Probe   string `json:"probe"`
}

// PrepareActivatedLaunch is intended for Manager.PrepareSnapshot. gameVersion
// must be freshly read from the selected installed game by the caller.
// Missing opt-in does not invoke the version callback or driver discovery.
func PrepareActivatedLaunch(ctx context.Context, root string, snapshot launch.Snapshot, gameVersion func(string) (string, error)) (launch.Snapshot, error) {
	return prepareActivatedLaunchOrContinue(ctx, root, snapshot, gameVersion, DriverIdentity)
}

// Prewarming is optional. Never pass an unverified cache to the game; launch
// without it and retain the reason for the launch status and diagnostics.
func prepareActivatedLaunchOrContinue(ctx context.Context, root string, snapshot launch.Snapshot, gameVersion func(string) (string, error), driverIdentity func(context.Context) (string, error)) (launch.Snapshot, error) {
	prepared, err := prepareActivatedLaunch(ctx, root, snapshot, gameVersion, driverIdentity)
	if err == nil {
		return prepared, nil
	}
	if ctx.Err() == context.Canceled {
		return launch.Snapshot{}, ctx.Err()
	}
	snapshot.Warnings = append(snapshot.Warnings, "预编译缓存本次未使用："+err.Error())
	return snapshot, nil
}

func prepareActivatedLaunch(ctx context.Context, root string, snapshot launch.Snapshot, gameVersion func(string) (string, error), driverIdentity func(context.Context) (string, error)) (launch.Snapshot, error) {
	// Ignore old prewarm activation for NAP DX12; do not prevent game launch.
	if snapshot.Profile.Game == "nap" && UsesDX12(snapshot.Profile) {
		return snapshot, nil
	}
	a, err := LoadActivation(root, snapshot.Profile.ID)
	if os.IsNotExist(err) {
		return snapshot, nil
	}
	if err != nil {
		return launch.Snapshot{}, err
	}
	if a.Inputs == nil {
		return launch.Snapshot{}, fmt.Errorf("旧启用记录缺少可复核输入，请停用后重新确认启用")
	}
	if gameVersion == nil || driverIdentity == nil {
		return launch.Snapshot{}, fmt.Errorf("无法核对当前游戏版本或驱动")
	}
	version, err := gameVersion(snapshot.Profile.Game)
	if err != nil {
		return launch.Snapshot{}, err
	}
	driver, err := driverIdentity(ctx)
	if err != nil {
		return launch.Snapshot{}, err
	}
	options := Options{Game: snapshot.Profile.Game, GameVersion: version, Tool: snapshot.Profile.Method.Tool, Archive: a.Inputs.Archive, Probe: a.Inputs.Probe, Driver: driver}
	_, current, _, _, err := normalize(options)
	if err != nil {
		return launch.Snapshot{}, err
	}
	prepared, err := PrepareBoundLaunchSnapshot(snapshot, true, a.Binding, a.Installation, a.Directory, a.WritableRoot, current)
	if !os.IsNotExist(err) {
		return prepared, err
	}
	// Clearing Mesa's cache can remove installed copies while the verified
	// source remains. Recheck both identity and receipt before restoring them.
	if err = a.Binding.Check(snapshot.Profile, current); err != nil {
		return launch.Snapshot{}, err
	}
	if _, err = restoreMount(ctx, a.Directory, a.WritableRoot, current, snapshot.Command.Environment, a.Installation); err != nil {
		return launch.Snapshot{}, err
	}
	return PrepareBoundLaunchSnapshot(snapshot, true, a.Binding, a.Installation, a.Directory, a.WritableRoot, current)
}
