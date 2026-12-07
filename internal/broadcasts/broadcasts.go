// Package broadcasts reads public official news. It never uses account credentials.
package broadcasts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

var Games = []string{"hk4e", "hkrpg", "nap", "bh3", "hyg"}
var gids = map[string]int{"hk4e": 2, "hkrpg": 6, "nap": 8, "bh3": 1, "hyg": 10}
var china = time.FixedZone("UTC+8", 8*3600)

const FreshFor = 6 * time.Hour

var ErrRefused = errors.New("官方公告访问受限")

type Event struct {
	ID, Code, Title, URL, WatchURL string
	Start, Published               int64
}
type Snapshot struct {
	Code    string
	Updated int64
	Events  []Event
}

func (s Snapshot) Fresh(now time.Time) bool {
	return s.Updated > 0 && s.Updated <= now.Unix()+60 && now.Unix()-s.Updated <= int64(FreshFor.Seconds())
}
func (e Event) Visible(now time.Time) bool {
	if e.Start > 0 {
		return e.Start > now.Add(-3*time.Hour).Unix() && e.Start < now.Add(60*24*time.Hour).Unix()
	}
	return e.Published > now.Add(-14*24*time.Hour).Unix() && e.Published <= now.Unix()+60
}
func GID(code string) int { return gids[code] }
func Candidate(title string) bool {
	// Lottery status is not programme status: a preview announcement can also host a giveaway.
	for _, word := range []string{"回顾", "讨论活动", "更新内容前瞻", "光锥前瞻", "角色前瞻", "助农", "招募"} {
		if strings.Contains(title, word) {
			return false
		}
	}
	if strings.Contains(title, "特别节目") {
		return strings.Contains(title, "预告") || strings.Contains(title, "直播")
	}
	if !strings.Contains(title, "前瞻") {
		return false
	}
	return strings.Contains(title, "预告") || strings.Contains(title, "直播") || strings.Contains(title, "版本内容前瞻")
}
func plain(raw string) string {
	z := html.NewTokenizer(strings.NewReader(raw))
	var b strings.Builder
	for {
		t := z.Next()
		if t == html.ErrorToken {
			break
		}
		if t == html.TextToken {
			b.Write(z.Text())
		}
	}
	return strings.Join(strings.Fields(b.String()), "")
}

var launch = regexp.MustCompile(`(?:前瞻|特别节目)[^。！？]{0,100}?(?:将于|定于|直播时间[:：]?|播出时间[:：]?)(?:(20[0-9]{2})年)?([0-9]{1,2})月([0-9]{1,2})日[^。！？0-9]{0,24}([0-9]{1,2})[:：]([0-9]{2})[^。！？]{0,24}?(?:播出|开播|开启|直播|开始)`)

// Only a sentence explicitly announcing a programme is eligible, never a lottery deadline.
func StartTime(content string, published int64) int64 {
	matches := launch.FindAllStringSubmatch(plain(content), -1)
	found := int64(0)
	for _, m := range matches {
		year := time.Unix(published, 0).In(china).Year()
		if m[1] != "" {
			year, _ = strconv.Atoi(m[1])
		}
		month, _ := strconv.Atoi(m[2])
		day, _ := strconv.Atoi(m[3])
		hour, _ := strconv.Atoi(m[4])
		minute, _ := strconv.Atoi(m[5])
		if month < 1 || month > 12 || day < 1 || day > 31 || hour > 23 || minute > 59 {
			continue
		}
		d := time.Date(year, time.Month(month), day, hour, minute, 0, 0, china)
		if m[1] == "" && d.Unix() < published-180*86400 {
			d = d.AddDate(1, 0, 0)
		}
		if d.Day() != day || d.Unix() < published-86400 || d.Unix() > published+60*86400 {
			continue
		}
		if found != 0 && found != d.Unix() {
			return 0
		}
		found = d.Unix()
	}
	return found
}
func watchURL(content string) string {
	z := html.NewTokenizer(strings.NewReader(content))
	for {
		t := z.Next()
		if t == html.ErrorToken {
			return ""
		}
		if t != html.StartTagToken {
			continue
		}
		tok := z.Token()
		if tok.Data != "a" {
			continue
		}
		for _, a := range tok.Attr {
			if a.Key != "href" {
				continue
			}
			u, e := url.Parse(a.Val)
			if e == nil && u.Scheme == "https" && u.Hostname() == "live.bilibili.com" && u.User == nil {
				return u.String()
			}
		}
	}
}

type post struct {
	ID      string `json:"post_id"`
	Game    int    `json:"game_id"`
	Title   string `json:"subject"`
	Content string `json:"content"`
	Created int64  `json:"created_at"`
	Deleted int    `json:"is_deleted"`
}
type newsEntry struct {
	Post post `json:"post"`
}
type Client struct {
	HTTP    *http.Client
	BaseURL string
}

func (c Client) get(ctx context.Context, path string, out any) error {
	base := c.BaseURL
	if base == "" {
		base = "https://bbs-api.miyoushe.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 HoyoCenter")
	req.Header.Set("Referer", "https://www.miyoushe.com/")
	h := c.HTTP
	if h == nil {
		h = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := h.Do(req)
	if err != nil {
		return fmt.Errorf("官方公告连接失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 403 || resp.StatusCode == 429 {
		return fmt.Errorf("%w：HTTP %d，未重试", ErrRefused, resp.StatusCode)
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("官方公告 HTTP %d，未重试", resp.StatusCode)
	}
	var envelope struct {
		Retcode int
		Message string
		Data    json.RawMessage
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 6<<20)).Decode(&envelope); err != nil {
		return fmt.Errorf("官方公告格式异常")
	}
	if envelope.Retcode != 0 {
		return fmt.Errorf("%w：返回 %d，未重试", ErrRefused, envelope.Retcode)
	}
	return json.Unmarshal(envelope.Data, out)
}
func (c Client) Fetch(ctx context.Context, code string, now time.Time) (Snapshot, error) {
	s := Snapshot{Code: code, Updated: now.Unix()}
	gid := GID(code)
	if gid == 0 {
		return s, fmt.Errorf("未核实的游戏公告来源")
	}
	seen := map[string]bool{}
	var candidates []post
	types := []int{2, 3, 1}
	if code == "bh3" {
		types = []int{1, 3, 2}
	}
	for _, typ := range types {
		last := ""
		// Two bounded pages catch fast-moving news columns, notably ZZZ's information feed.
		for page := 0; page < 2; page++ {
			var data struct {
				List   []newsEntry
				LastID json.RawMessage `json:"last_id"`
				IsLast bool            `json:"is_last"`
			}
			path := fmt.Sprintf("/painter/api/getNewsList?gids=%d&type=%d&page_size=50", gid, typ)
			if last != "" {
				path += "&last_id=" + url.QueryEscape(last)
			}
			if err := c.get(ctx, path, &data); err != nil {
				return s, err
			}
			recent := false
			for _, entry := range data.List {
				p := entry.Post
				if p.Created >= now.Add(-14*24*time.Hour).Unix() {
					recent = true
				}
				if seen[p.ID] || !Candidate(p.Title) || p.Created < now.Add(-14*24*time.Hour).Unix() || p.Created > now.Unix()+60 || p.Deleted != 0 {
					continue
				}
				seen[p.ID] = true
				candidates = append(candidates, p)
			}
			next := strings.Trim(string(data.LastID), string(rune(34)))
			if data.IsLast || len(data.List) < 50 || !recent || next == "" || next == "null" || next == last {
				break
			}
			last = next
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Created > candidates[j].Created })
	// Bounded detail reads; never retry a refused endpoint.
	if len(candidates) > 3 {
		candidates = candidates[:3]
	}
	eventTimes := map[int64]bool{}
	for _, p := range candidates {
		if _, err := strconv.ParseUint(p.ID, 10, 64); err != nil {
			continue
		}
		var data struct {
			Post struct {
				Post post
				User struct{ Certification struct{ Type int } }
			}
		}
		if err := c.get(ctx, "/post/wapi/getPostFull?post_id="+p.ID, &data); err != nil {
			return s, err
		}
		full := data.Post.Post
		if full.ID != p.ID || full.Game != gid || full.Deleted != 0 || data.Post.User.Certification.Type != 1 || !Candidate(full.Title) {
			continue
		}
		text := plain(full.Content)
		if !strings.Contains(text, "特别节目") && !strings.Contains(text, "直播") {
			continue
		}
		e := Event{ID: full.ID, Code: code, Title: full.Title, Published: full.Created, Start: StartTime(full.Content, full.Created), URL: "https://www.miyoushe.com/" + map[string]string{"hk4e": "ys", "hkrpg": "sr", "nap": "zzz", "bh3": "bh3", "hyg": "hyg"}[code] + "/article/" + full.ID, WatchURL: watchURL(full.Content)}
		if e.Visible(now) && (e.Start == 0 || !eventTimes[e.Start]) {
			eventTimes[e.Start] = true
			s.Events = append(s.Events, e)
		}
	}
	return s, nil
}
func Load(path, code string) (Snapshot, error) {
	s := Snapshot{Code: code}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if len(b) > 1<<20 {
		return s, fmt.Errorf("前瞻缓存过大")
	}
	err = json.Unmarshal(b, &s)
	if err != nil || s.Code != code {
		return Snapshot{Code: code}, fmt.Errorf("前瞻缓存无效")
	}
	return s, nil
}
func Save(path string, s Snapshot) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".broadcast-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
