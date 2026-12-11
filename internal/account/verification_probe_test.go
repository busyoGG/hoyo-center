package account

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
)

func TestVerificationReadonlyProbe(t *testing.T) {
	if os.Getenv("HOYO_VERIFY_PROBE") != "1" {
		t.Skip()
	}
	web, s, err := NewVault().Load()
	if err != nil {
		t.Fatal(err)
	}
	c := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	roles, err := c.AppRoles(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, r := range roles {
		if len(BattleModes(r.GameBiz)) == 0 || seen[r.GameBiz] {
			continue
		}
		seen[r.GameBiz] = true
		_, err = c.FetchChronicle(ctx, web, s, r, "notes", false)
		var gate *VerificationRequired
		if !errors.As(err, &gate) {
			t.Log(r.GameBiz, "no verification challenge", err)
			continue
		}
		v, err := c.CreateVerification(ctx, gate)
		if err != nil {
			t.Log(r.GameBiz, "create challenge", err)
			continue
		}
		switch {
		case v.Challenge != "": // geetest v3 (BH3, ZZZ, HYG)
			t.Log(r.GameBiz, "official v3 challenge created", "gt", v.GT != "")
			if r.GameBiz == "nap_cn" {
				b, _ := json.Marshal(map[string]any{"gt": v.GT, "challenge": v.Challenge, "product": "bind", "offline": false, "new_captcha": true})
				if err := os.WriteFile("/tmp/hoyo-verification-config.json", b, 0600); err != nil {
					t.Fatal(err)
				}
			}
		case v.CaptchaID != "": // geetest v4 (Genshin, HSR)
			t.Log(r.GameBiz, "official v4 challenge created", v.RiskType != "")
			if r.GameBiz == "hkrpg_cn" {
				b, _ := json.Marshal(map[string]string{"captchaId": v.CaptchaID, "riskType": v.RiskType, "language": "zho", "product": "bind"})
				if err := os.WriteFile("/tmp/hoyo-verification-config.json", b, 0600); err != nil {
					t.Fatal(err)
				}
			}
		default:
			t.Log(r.GameBiz, "challenge created without captcha fields")
		}
	}
}
