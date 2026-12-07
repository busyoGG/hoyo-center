package wiki

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestCapturedWikiDocuments(t *testing.T) {
	dir := os.Getenv("HOYO_WIKI_REPLAY")
	if dir == "" {
		t.Skip("explicit public response replay")
	}
	for _, file := range []string{"genshin-entry.json", "zzz-entry.json", "zzz-established-entry.json", "sr_wiki-detail.json", "bh3_wiki-detail.json", "hk4e-equipment.json", "hkrpg-equipment.json", "nap-equipment.json", "bh3-equipment.json"} {
		t.Run(file, func(t *testing.T) {
			b, e := os.ReadFile(dir + "/" + file)
			if e != nil {
				t.Fatal(e)
			}
			var env struct{ Data map[string]any }
			if e = json.Unmarshal(b, &env); e != nil {
				t.Fatal(e)
			}
			doc, e := ParseDocument(env.Data)
			if e != nil {
				t.Fatal(e)
			}
			blocks := 0
			for _, sec := range doc.Sections {
				blocks += len(sec.Blocks)
				for _, b := range sec.Blocks {
					if strings.Contains(b.Text, "<script") {
						t.Fatal("unparsed script")
					}
				}
			}
			if blocks == 0 {
				t.Fatal("no body")
			}
			t.Log(doc.Name, len(doc.Sections), blocks)
		})
	}
}
func TestPublicClientAndRefusal(t *testing.T) {
	calls := 0
	c := Client{HTTP: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatal("credentials in public request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"retcode":-3005,"data":null}`)), Header: make(http.Header)}, nil
	})}}
	if _, e := c.Detail(context.Background(), "hk4e", "123"); e != ErrRefused {
		t.Fatal(e)
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	if _, e := c.Detail(context.Background(), "hyg", "1"); e != ErrRefused || calls != 1 {
		t.Fatal("unsupported detail contacted network", e)
	}
	if _, e := c.Detail(context.Background(), "hk4e", "../../"); e == nil {
		t.Fatal("bad ID")
	}
}
func TestWikiParsingSafetyAndCache(t *testing.T) {
	d, e := ParseDocument(map[string]any{"page": map[string]any{"id": "5", "name": "测试角色", "modules": []any{map[string]any{"name": "技能", "components": []any{map[string]any{"data": `{"list":[{"title":"技能名称","desc":"<p>范围伤害</p><script>bad()</script>","icon":"https://evil.example/a.png"}]}`}}}, map[string]any{"name": "隐藏", "is_hidden": true, "components": []any{map[string]any{"data": `{"text":"不能显示"}`}}}}}})
	if e != nil {
		t.Fatal(e)
	}
	if len(d.Sections) != 1 || len(d.Sections[0].Blocks) < 2 {
		t.Fatal(d)
	}
	for _, b := range d.Sections[0].Blocks {
		if b.Icon != "" || strings.Contains(b.Text, "bad()") {
			t.Fatal(b)
		}
	}
	s := Store{Root: t.TempDir()}
	if e = s.Save("hk4e", "entry/5", d); e != nil {
		t.Fatal(e)
	}
	var got Document
	if _, e = s.Load("hk4e", "entry/5", &got); e != nil || got.ID != "5" {
		t.Fatal(e, got)
	}
	if _, e = s.Load("hkrpg", "entry/5", &got); e == nil {
		t.Fatal("cross game cache")
	}
	if safeImage("https://mihoyo.com.evil.test/a") != "" {
		t.Fatal("bad host accepted")
	}
	if Original("hk4e", "../") == "" {
		t.Fatal("missing source")
	}
}
