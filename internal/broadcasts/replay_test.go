package broadcasts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Explicit local replay of already captured public responses; never performs network requests.
func TestReplayCapturedOfficialBroadcast(t *testing.T) {
	root := os.Getenv("HOYO_BROADCAST_REPLAY_DIR")
	if root == "" {
		t.Skip("explicit local replay only")
	}
	for _, tc := range []struct{ file, code string }{{"starrail", "hkrpg"}, {"genshin", "hk4e"}} {
		b, e := os.ReadFile("testdata/" + tc.file + ".json")
		if e != nil {
			t.Fatal(e)
		}
		var v struct {
			Data struct{ Post struct{ Post post } }
		}
		if e = json.Unmarshal(b, &v); e != nil {
			t.Fatal(e)
		}
		p := v.Data.Post.Post
		now := time.Now()
		s := Snapshot{Code: tc.code, Updated: now.Unix()}
		e1 := Event{ID: p.ID, Code: tc.code, Title: p.Title, Start: StartTime(p.Content, p.Created), Published: p.Created, URL: "https://www.miyoushe.com/" + map[string]string{"hkrpg": "sr", "hk4e": "ys"}[tc.code] + "/article/" + p.ID, WatchURL: watchURL(p.Content)}
		if e1.Visible(now) {
			s.Events = append(s.Events, e1)
		}
		if e = Save(filepath.Join(root, tc.code+".json"), s); e != nil {
			t.Fatal(e)
		}
		t.Log(tc.code, len(s.Events), time.Unix(e1.Start, 0).In(china))
	}
}
