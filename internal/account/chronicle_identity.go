package account

// Chronicle role.region can be the display name (e.g. 天空岛), unlike binding
// responses whose region is a server code. Accept only the selected, owned role's
// exact name; all UID, server-code and nested identity checks remain in force.
func validateChronicleIdentity(d Object, r Role) error {
	identityData := d
	if role := object(d["role"]); role != nil {
		if v := first(role, "role_id"); v != "" && v != r.GameUID {
			return ErrRoleMismatch
		}
		if v := first(role, "server"); v != "" && v != r.Region {
			return ErrRoleMismatch
		}
		if r.RegionName != "" && text(role["region"]) == r.RegionName {
			copyRole := Object{}
			for k, v := range role {
				copyRole[k] = v
			}
			copyRole["region"] = r.Region
			identityData = Object{}
			for k, v := range d {
				identityData[k] = v
			}
			identityData["role"] = copyRole
		}
	}
	return validateIdentity(identityData, r)
}
