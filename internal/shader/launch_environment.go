package shader

// LaunchEnvironment returns the current launch environment only after checking
// both the published source and its installed copies. The caller must pass the
// effective environment (including inherited overrides), not a saved receipt's
// environment. enabled must come from explicit user consent for this profile.
// This function never installs, repairs, enables, or launches anything.
func LaunchEnvironment(enabled bool, installed Installation, dir, root string, current Identity, environment map[string]string) (map[string]string, error) {
	if !enabled {
		return cloneLaunchEnvironment(environment), nil
	}
	if err := CheckInstallation(installed, dir, root, current, environment); err != nil {
		return nil, err
	}
	// Recompute from current settings. Never replay a receipt's old environment:
	// unrelated launch settings may have changed since installation.
	plan, err := PlanMount(dir, root, current, environment)
	if err != nil {
		return nil, err
	}
	return plan.Environment, nil
}

func cloneLaunchEnvironment(environment map[string]string) map[string]string {
	out := make(map[string]string, len(environment))
	for key, value := range environment {
		out[key] = value
	}
	return out
}
