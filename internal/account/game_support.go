package account

// GameSupport keeps official account capabilities independent of launcher features.
// A missing capability must not fall through to another game's API or terminology.
type GameSupport struct {
	Code, Biz, Name                              string
	Overview, Characters, Notes, Calendar, Gacha bool
}

var AccountGames = []GameSupport{
	{"hk4e", "hk4e_cn", "原神", true, true, true, true, true},
	{"hkrpg", "hkrpg_cn", "星穹铁道", true, true, true, true, true},
	{"nap", "nap_cn", "绝区零", true, true, true, true, true},
	{"bh3", "bh3_cn", "崩坏3", true, true, true, false, false},
	{"hyg", "hyg_cn", "星布谷地", true, true, false, false, false},
}

func Game(code string) GameSupport {
	for _, g := range AccountGames {
		if g.Code == code || g.Biz == code {
			return g
		}
	}
	return GameSupport{}
}
func SupportedGameBiz(biz string) bool { return Game(biz).Biz == biz && biz != "" }
