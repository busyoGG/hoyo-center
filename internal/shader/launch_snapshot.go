package shader

import "github.com/busyoGG/hoyo-center/internal/launch"

// PrepareLaunchSnapshot validates a separately consented installation against
// the final environment and returns a snapshot with prewarm variables on the
// game command only. BuildSnapshot may share the game and DPI environment maps;
// replacing (never mutating) the map keeps all auxiliary stages unchanged.
// The caller must recompute current identity for the selected profile first.
// It does not persist settings, launch a process, or install cache files.
func PrepareLaunchSnapshot(snapshot launch.Snapshot, enabled bool, installed Installation, dir, root string, current Identity) (launch.Snapshot, error) {
	env, err := LaunchEnvironment(enabled, installed, dir, root, current, snapshot.Command.Environment)
	if err != nil {
		return launch.Snapshot{}, err
	}
	snapshot.Command.Environment = env
	return snapshot, nil
}
