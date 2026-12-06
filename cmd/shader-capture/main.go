// Command shader-capture launches a configured game with a read-only Vulkan
// capture layer attached.
//
// It reuses the exact launch profile the application uses (same argv, same
// environment, same Prefix) and adds only capture variables: never game files,
// Prefix settings, compatibility DLLs or cache configuration. The game is meant
// to be closed by the user, so its own exit path runs normally.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/busyoGG/hoyo-center/internal/launch"
)

func main() {
	var (
		profileFile = flag.String("profiles", defaultProfiles(), "launch profile store")
		game        = flag.String("game", "nap", "game code")
		name        = flag.String("profile", "", "profile id or name (default: the default profile)")
		captureDir  = flag.String("capture", "", "directory for capture artefacts")
		layerDir    = flag.String("layer", "", "directory holding libhoyopsolayer.so and its JSON")
		print_      = flag.Bool("print", false, "print the resolved command and exit")
	)
	flag.Parse()
	if err := run(*profileFile, *game, *name, *captureDir, *layerDir, *print_); err != nil {
		fmt.Fprintln(os.Stderr, "shader-capture:", err)
		os.Exit(1)
	}
}

func defaultProfiles() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "launch.json"
	}
	return filepath.Join(dir, "hoyo-center", "launch.json")
}

func pick(store launch.ProfileStore, game, name string) (launch.Profile, error) {
	profiles := store.ForGame(game)
	if len(profiles) == 0 {
		return launch.Profile{}, fmt.Errorf("no %s profile in the store", game)
	}
	if name == "" {
		if p := store.DefaultFor(game); p != nil {
			return *p, nil
		}
		return profiles[0], nil
	}
	for _, p := range profiles {
		if p.ID == name || p.Name == name {
			return p, nil
		}
	}
	return launch.Profile{}, fmt.Errorf("profile %q not found for %s", name, game)
}

func run(profileFile, game, name, captureDir, layerDir string, printOnly bool) error {
	store, err := launch.LoadProfiles(profileFile)
	if err != nil {
		return err
	}
	profile, err := pick(store, game, name)
	if err != nil {
		return err
	}
	snapshot, err := launch.BuildSnapshot(profile)
	if err != nil {
		return err
	}
	if captureDir == "" || layerDir == "" {
		if !printOnly {
			return errors.New("-capture and -layer are required")
		}
	}
	if captureDir != "" {
		if err := os.MkdirAll(filepath.Join(captureDir, "spv"), 0o755); err != nil {
			return err
		}
	}
	layer := filepath.Join(layerDir, "libhoyopsolayer.so")
	if captureDir != "" {
		if _, err := os.Stat(layer); err != nil {
			return fmt.Errorf("capture layer missing: %w", err)
		}
	}

	env := map[string]string{}
	for k, v := range snapshot.Command.Environment {
		env[k] = v
	}
	additions := map[string]string{
		"VK_LAYER_PATH":         layerDir,
		"VK_INSTANCE_LAYERS":    "VK_LAYER_hoyo_PSOCapture",
		"HOYO_NAP_PSO_LOG":      filepath.Join(captureDir, "pso.jsonl"),
		"VKD3D_SHADER_DUMP_PATH": filepath.Join(captureDir, "spv"),
	}
	for k, v := range additions {
		if old, ok := env[k]; ok && old != v {
			return fmt.Errorf("%s is already set in the profile (%s); refusing to override the user's configuration", k, old)
		}
		env[k] = v
	}

	command := exec.Command(snapshot.Command.Argv[0], snapshot.Command.Argv[1:]...)
	command.Dir = snapshot.Command.Cwd
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	command.Env = os.Environ()
	for k, v := range env {
		command.Env = append(command.Env, k+"="+v)
	}

	fmt.Printf("profile=%s game=%s\nargv=%q\ncwd=%s\ncapture=%s\n", profile.Name, profile.Game, snapshot.Command.Argv, snapshot.Command.Cwd, captureDir)
	if printOnly {
		return nil
	}
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			fmt.Printf("game exited with %d (capture kept)\n", exit.ExitCode())
			return nil
		}
		return err
	}
	fmt.Println("game exited normally (capture kept)")
	return nil
}
