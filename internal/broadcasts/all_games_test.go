package broadcasts

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBroadcastAllFiveOfficialSources(t *testing.T) {
	for _, tc := range []struct {
		file, code               string
		month, day, hour, minute int
		live                     bool
	}{
		{"genshin", "hk4e", 12, 4, 20, 0, true}, {"starrail", "hkrpg", 12, 11, 19, 30, true}, {"zzz", "nap", 11, 20, 18, 30, true}, {"honkai3", "bh3", 0, 0, 0, 0, false}, {"petitplanet", "hyg", 11, 1, 19, 0, true},
	} {
		t.Run(tc.code, func(t *testing.T) {
			b, e := os.ReadFile("testdata/" + tc.file + ".json")
			if e != nil {
				t.Fatal(e)
			}
			var raw struct {
				Data struct{ Post struct{ Post post } }
			}
			json.Unmarshal(b, &raw)
			p := raw.Data.Post.Post
			c := Client{HTTP: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				body := b
				if strings.Contains(r.URL.Path, "getNewsList") {
					if r.URL.Query().Get("gids") != strings.TrimSpace(jsonNumber(GID(tc.code))) {
						t.Fatal("wrong game source", r.URL)
					}
					body, _ = json.Marshal(map[string]any{"retcode": 0, "data": map[string]any{"list": []newsEntry{{Post: p}}, "is_last": true}})
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
			})}}
			s, e := c.Fetch(context.Background(), tc.code, time.Unix(p.Created, 0))
			if e != nil {
				t.Fatal(e)
			}
			if !tc.live {
				if len(s.Events) != 0 {
					t.Fatal("text preview incorrectly treated as broadcast")
				}
				return
			}
			if len(s.Events) != 1 {
				t.Fatal(s)
			}
			want := time.Date(2026, time.Month(tc.month), tc.day, tc.hour, tc.minute, 0, 0, china).Unix()
			if s.Events[0].Start != want || s.Events[0].Code != tc.code {
				t.Fatal(s.Events[0], want)
			}
		})
	}
}
func jsonNumber(n int) string { b, _ := json.Marshal(n); return string(b) }
func TestBroadcastNewsSecondPage(t *testing.T) {
	b, e := os.ReadFile("testdata/zzz.json")
	if e != nil {
		t.Fatal(e)
	}
	var raw struct {
		Data struct{ Post struct{ Post post } }
	}
	json.Unmarshal(b, &raw)
	p := raw.Data.Post.Post
	second := false
	c := Client{HTTP: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		body := b
		if strings.Contains(r.URL.Path, "getNewsList") {
			list := []newsEntry{}
			last := 0
			if r.URL.Query().Get("type") == "3" {
				if r.URL.Query().Get("last_id") == "50" {
					second = true
					list = append(list, newsEntry{Post: p})
				} else {
					last = 50
					for i := 0; i < 50; i++ {
						list = append(list, newsEntry{Post: post{ID: jsonNumber(i + 1), Title: "ordinary news", Created: p.Created}})
					}
				}
			}
			body, _ = json.Marshal(map[string]any{"retcode": 0, "data": map[string]any{"list": list, "last_id": last}})
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})}}
	s, e := c.Fetch(context.Background(), "nap", time.Unix(p.Created, 0))
	if e != nil || !second || len(s.Events) != 1 {
		t.Fatal(s, e, second)
	}
}
