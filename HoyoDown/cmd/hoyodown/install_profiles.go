package main

// Profiles define the evidenced release identity and runtime files to verify.
// Audio management paths in launcher configuration are not a requirement to
// invent files absent from the official full manifests. First-run hot updates
// are outside this manifest deployment contract; launch compatibility is untested.
type installProfile struct {
	recipe, version, packageID, buildID string
	required                            []string
	sources                             []string
}

func installProfileFor(code, region string) (installProfile, bool) {
	if region != "cn" {
		return installProfile{}, false
	}
	switch code {
	case "hk4e":
		return installProfile{installRecipe, "7.2.0", "8xfMve0uwQ", "asDgc67wRUeO", []string{"YuanShen.exe", "YuanShen_Data/globalgamemanagers", "YuanShen_Data/boot.config", "pkg_version"}, []string{installRuntimeSource}}, true
	case "hyg":
		return installProfile{"hyg-cn-official-full-1.0-v1", "1.0.0", "tandcWuNpH", "MGbZdCUERe2N", []string{"PetitPlanet.exe", "GameAssembly.dll", "UnityPlayer.dll", "PetitPlanet_Data/globalgamemanagers", "PetitPlanet_Data/boot.config"}, []string{"docs/install-cache-support.md#星布谷地国服完整清单部署", "https://hyp-api.mihoyo.com/hyp/hyp-connect/api/getGameConfigs (hyg_cn launch configuration)"}}, true
	}
	return installProfile{}, false
}
func installRecipeFor(p installContent) string {
	profile, _ := installProfileFor(p.Code, p.Region)
	return profile.recipe
}
