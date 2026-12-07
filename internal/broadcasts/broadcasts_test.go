package broadcasts

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestOfficialBroadcastResponses(t *testing.T) {
	for _, tc := range []struct {
		name, code        string
		day, hour, minute int
	}{{"genshin", "hk4e", 4, 20, 0}, {"starrail", "hkrpg", 11, 19, 30}} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := os.ReadFile("testdata/" + tc.name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var raw struct {
				Data struct{ Post struct{ Post post } }
			}
			if err = json.Unmarshal(b, &raw); err != nil {
				t.Fatal(err)
			}
			p := raw.Data.Post.Post
			got := StartTime(p.Content, p.Created)
			want := time.Date(2026, 12, tc.day, tc.hour, tc.minute, 0, 0, china).Unix()
			if got != want {
				t.Fatalf("got %v want %v", time.Unix(got, 0), time.Unix(want, 0))
			}
			calls := 0
			c := Client{HTTP: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				calls++
				body := b
				if strings.Contains(r.URL.Path, "getNewsList") {
					v, _ := json.Marshal(map[string]any{"retcode": 0, "data": map[string]any{"list": []newsEntry{{Post: p}}}})
					body = v
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
			})}}
			now := time.Unix(p.Created, 0)
			s, e := c.Fetch(context.Background(), tc.code, now)
			if e != nil || len(s.Events) != 1 || s.Events[0].Start != want || calls != 4 {
				t.Fatal(s, e, calls)
			}
			path := filepath.Join(t.TempDir(), "broadcast.json")
			if e = Save(path, s); e != nil {
				t.Fatal(e)
			}
			loaded, e := Load(path, tc.code)
			if e != nil || len(loaded.Events) != 1 {
				t.Fatal(loaded, e)
			}
			if _, e = Load(path, "other"); e == nil {
				t.Fatal("wrong game accepted")
			}
			if s.Events[0].Visible(time.Unix(want, 0).Add(3 * time.Hour)) {
				t.Fatal("ended broadcast retained")
			}
		})
	}
}
func TestBroadcastDateNotLotteryOrGuessed(t *testing.T) {
	published := time.Date(2026, 12, 1, 12, 0, 0, 0, china).Unix()
	for _, s := range []string{"前瞻讨论活动时间：2026年12月4日20:00，赢取奖励", "前瞻特别节目预告，敬请期待", "特别节目将于2026年13月11日19:30播出", "特别节目将于2026年12月4日20:00播出。特别节目将于2026年12月5日20:00播出。"} {
		if StartTime(s, published) != 0 {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"全新角色宣传PV", "前瞻特别节目回顾长图", "前瞻讨论活动开启"} {
		if Candidate(s) {
			t.Fatal(s)
		}
	}
	if watchURL("<a href='https://live.bilibili.com/123'>直播</a>") != "https://live.bilibili.com/123" {
		t.Fatal("official room lost")
	}
	if watchURL("<a href='https://live.bilibili.com.evil.test/'>直播</a>") != "" {
		t.Fatal("unsafe room")
	}
}
func TestBroadcastRefusalStopsNoRetry(t *testing.T) {
	calls := 0
	c := Client{HTTP: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader("denied"))}, nil
	})}}
	_, err := c.Fetch(context.Background(), "hkrpg", time.Now())
	if !errors.Is(err, ErrRefused) || calls != 1 {
		t.Fatal(err, calls)
	}
}
func TestBroadcastFreshness(t *testing.T) {
	now := time.Now()
	s := Snapshot{Updated: now.Unix()}
	if !s.Fresh(now) || s.Fresh(now.Add(FreshFor+time.Second)) {
		t.Fatal("freshness")
	}
}
