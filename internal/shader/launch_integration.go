package shader

import (
	"context"
	"path/filepath"
	"time"

	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/busyoGG/hoyo-center/internal/updater"
)

func ActivationRoot() string { return filepath.Join(launch.StateDir(), "shader-activations") }

// ConfigureManager is called once before publishing a launch manager. No file
// reads/writes or subprocesses occur until the subsequent snapshot preparation.
func ConfigureManager(m *launch.Manager) error {
	root := ActivationRoot()
	m.PrepareSnapshot = func(snapshot launch.Snapshot) (launch.Snapshot, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		return PrepareActivatedLaunch(ctx, root, snapshot, func(code string) (string, error) {
			engine, err := updater.New(m.Root)
			if err != nil {
				return "", err
			}
			return engine.Config.Version(code)
		})
	}
	return nil
}
