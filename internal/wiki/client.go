// Package wiki is a public, on-demand reader of MiYouShe's community Wiki.
// No account credentials, whole-site crawling or script execution is involved.
package wiki

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const FreshFor = 24 * time.Hour

var ErrRefused = errors.New("Wiki 来源暂时限制访问；未自动重试")

type Source struct {
	Code, App, Path, Title, EntryPath string
	Detail                            bool
}

var sources = map[string]Source{
	"hk4e":  {"hk4e", "ys_obc", "ys/obc", "观测枢", "genshin", true},
	"hkrpg": {"hkrpg", "sr_wiki", "sr/wiki", "开拓者笔记", "", true},
	"nap":   {"nap", "zzz_wiki", "zzz/wiki", "绳网情报站", "zzz", true},
	"bh3":   {"bh3", "bh3_wiki", "bh3/wiki", "圣芙蕾雅档案馆", "", true},
	"hyg":   {"hyg", "hyg_wiki", "planet/wiki", "繁星档案馆", "hyg", false},
}

func Game(code string) (Source, bool) { v, ok := sources[code]; return v, ok }
func Original(code, id string) string {
	s, ok := Game(code)
	if !ok {
		return ""
	}
	root := "https://baike.mihoyo.com/" + s.Path + "/"
	if !validID(id) {
		return root
	}
	return root + "content/" + id + "/detail"
}
func validID(id string) bool { v, e := strconv.ParseUint(id, 10, 64); return e == nil && v > 0 }

type Category struct{ ID, Name string }
type Entry struct{ ID, Name, Icon, Summary string }
type Listing struct {
	Categories []Category
	Entries    []Entry
	Updated    int64
}
type Document struct {
	ID, Name, Icon, Summary, Author, Editor, Modified string
	Sections                                          []Section
	Partial                                           bool
	Updated                                           int64
}
type Section struct {
	Title  string
	Blocks []Block
}
type Block struct {
	Title, Text, Icon, EntryID, URL string
	Heading                         bool
}
type Client struct{ HTTP *http.Client }

const publicBase = "https://act-api-takumi-static.mihoyo.com"

func (c Client) get(ctx context.Context, path string, q url.Values, app string) (map[string]any, error) {
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" || r.URL.Host != "act-api-takumi-static.mihoyo.com" || len(via) > 3 {
				return errors.New("Wiki redirect rejected")
			}
			return nil
		}}
	}
	req, e := http.NewRequestWithContext(ctx, "GET", publicBase+path+"?"+q.Encode(), nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "HoyoCenter/1.0 (public Wiki reader)")
	req.Header.Set("Referer", "https://www.miyoushe.com/")
	req.Header.Set("x-rpc-wiki_app", app)
	r, e := client.Do(req)
	if e != nil {
		return nil, e
	}
	defer r.Body.Close()
	if r.StatusCode == 403 || r.StatusCode == 429 {
		return nil, ErrRefused
	}
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("Wiki HTTP %d", r.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 12*1024*1024+1))
	if e != nil {
		return nil, e
	}
	if len(b) > 12*1024*1024 {
		return nil, errors.New("Wiki response too large")
	}
	var env struct {
		Retcode int
		Message string
		Data    map[string]any
	}
	if e = json.Unmarshal(b, &env); e != nil {
		return nil, e
	}
	if env.Retcode != 0 {
		if env.Retcode == -3005 || env.Retcode == -100 || env.Retcode == 1034 || env.Retcode == 10035 {
			return nil, ErrRefused
		}
		return nil, fmt.Errorf("Wiki %d：%s", env.Retcode, env.Message)
	}
	if env.Data == nil {
		return nil, errors.New("Wiki returned no data")
	}
	return env.Data, nil
}
func (c Client) Directory(ctx context.Context, code string) (Listing, error) {
	s, ok := Game(code)
	if !ok {
		return Listing{}, errors.New("unknown Wiki game")
	}
	d, e := c.get(ctx, "/common/blackboard/"+s.App+"/v1/home/map", url.Values{"app_sn": {s.App}}, "")
	if e != nil {
		return Listing{}, e
	}
	out := Listing{Updated: time.Now().Unix()}
	seen := map[string]bool{}
	var walk func([]any)
	walk = func(xs []any) {
		for _, v := range xs {
			o := obj(v)
			name := str(o["name"])
			if hidden(o) {
				continue
			}
			id := str(o["id"])
			children := arr(o["children"])
			if len(children) == 0 && validID(id) && !seen[id] {
				seen[id] = true
				out.Categories = append(out.Categories, Category{id, name})
			}
			walk(children)
		}
	}
	for _, v := range arr(d["list"]) {
		o := obj(v)
		if strings.Contains(str(o["name"]), "图鉴") {
			walk(arr(o["children"]))
		}
	}
	if len(out.Categories) == 0 {
		return Listing{}, errors.New("Wiki 分类结构尚未适配")
	}
	return out, nil
}
func (c Client) List(ctx context.Context, code, category, query string) (Listing, error) {
	s, ok := Game(code)
	if !ok {
		return Listing{}, errors.New("unknown Wiki game")
	}
	q := url.Values{"app_sn": {s.App}, "page": {"1"}, "size": {"100"}}
	path := "/common/blackboard/" + s.App
	search := strings.TrimSpace(query) != ""
	if search {
		if len([]rune(query)) > 80 {
			return Listing{}, errors.New("搜索词不能超过 80 字")
		}
		path += "/v1/search/content"
		q.Set("keyword", strings.TrimSpace(query))
	} else {
		if !validID(category) {
			return Listing{}, errors.New("invalid Wiki category")
		}
		path += "/v1/home/content/list"
		q.Set("channel_id", category)
	}
	d, e := c.get(ctx, path, q, "")
	if e != nil {
		return Listing{}, e
	}
	out := Listing{Updated: time.Now().Unix()}
	list := arr(d["list"])
	if !search {
		if len(list) == 0 {
			return out, nil
		}
		list = arr(obj(list[0])["list"])
	}
	seen := map[string]bool{}
	for _, v := range list {
		o := obj(v)
		id := str(o["content_id"])
		if search {
			id = str(o["id"])
		}
		if !validID(id) || seen[id] || hidden(o) {
			continue
		}
		seen[id] = true
		name := Plain(str(o["title"]))
		if name == "" {
			continue
		}
		out.Entries = append(out.Entries, Entry{id, name, safeImage(str(o["icon"])), Plain(str(o["summary"]))})
	}
	return out, nil
}
func (c Client) Detail(ctx context.Context, code, id string) (Document, error) {
	s, ok := Game(code)
	if !ok || !validID(id) {
		return Document{}, errors.New("invalid Wiki entry")
	}
	if !s.Detail {
		return Document{}, ErrRefused
	}
	path := "/common/blackboard/" + s.App + "/v1/content/info"
	q := url.Values{"app_sn": {s.App}, "content_id": {id}}
	if s.EntryPath != "" {
		path = "/hoyowiki/" + s.EntryPath + "/wapi/entry_page"
		q = url.Values{"entry_page_id": {id}}
	}
	d, e := c.get(ctx, path, q, s.EntryPath)
	if e != nil {
		return Document{}, e
	}
	doc, e := ParseDocument(d)
	if e != nil {
		return doc, e
	}
	if doc.ID != id {
		return Document{}, errors.New("Wiki 返回的词条与请求不一致")
	}
	doc.Updated = time.Now().Unix()
	return doc, nil
}
func obj(v any) map[string]any { m, _ := v.(map[string]any); return m }
func arr(v any) []any          { a, _ := v.([]any); return a }
func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return string(x)
	}
	return ""
}
func hidden(m map[string]any) bool { return m["is_hidden"] == true || m["hidden"] == true }

// Cache only public data, atomically; never account identity or credentials.
type Store struct{ Root string }

func (s Store) path(code, key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(s.Root, code, fmt.Sprintf("%x.json", sum[:]))
}
func (s Store) Load(code, key string, out any) (int64, error) {
	if _, ok := Game(code); !ok {
		return 0, errors.New("invalid game")
	}
	b, e := os.ReadFile(s.path(code, key))
	if e != nil {
		return 0, e
	}
	var env struct {
		Version int
		Updated int64
		Data    json.RawMessage
	}
	if e = json.Unmarshal(b, &env); e != nil {
		return 0, e
	}
	if env.Version != 1 {
		return 0, errors.New("old Wiki cache")
	}
	return env.Updated, json.Unmarshal(env.Data, out)
}
func (s Store) Save(code, key string, data any) error {
	if _, ok := Game(code); !ok {
		return errors.New("invalid game")
	}
	b, e := json.Marshal(struct {
		Version int
		Updated int64
		Data    any
	}{1, time.Now().Unix(), data})
	if e != nil {
		return e
	}
	path := s.path(code, key)
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".wiki-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
