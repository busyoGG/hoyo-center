package updater

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/updater/zstd"
)

type Catalog struct {
	Client                                 *http.Client
	API, Launcher, Sophon, PlatApp, Region string
}

func newCatalog(c Config) Catalog {
	cat := Catalog{Client: &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: 20 * time.Second}).DialContext, ResponseHeaderTimeout: 30 * time.Second}}, API: "https://hyp-api.mihoyo.com", Launcher: "jGHBHlcOq1", Sophon: "https://api-takumi.mihoyo.com", PlatApp: "ddxf5qt290cg", Region: c.SophonRegion}
	if c.Region != "cn" {
		cat.API = "https://sg-hyp-api.hoyoverse.com"
		cat.Launcher = "VYTpXlbWo8"
		cat.Sophon = "https://sg-public-api.hoyoverse.com"
		cat.PlatApp = "ddxf6vlr1reo"
	}
	return cat
}
func (c Catalog) get(ctx context.Context, u string) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", u, nil)
	if e != nil {
		return nil, e
	}
	res, e := c.Client.Do(req)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %s: %s", res.Status, u)
	}
	return io.ReadAll(res.Body)
}
func (c Catalog) json(ctx context.Context, u string) (map[string]any, error) {
	b, e := c.get(ctx, u)
	if e != nil {
		return nil, e
	}
	var m map[string]any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if e = d.Decode(&m); e != nil {
		return nil, e
	}
	if n, ok := m["retcode"]; ok && fmt.Sprint(n) != "0" {
		return nil, fmt.Errorf("官方接口未返回可用数据: %v", m["message"])
	}
	return m, nil
}
func (c Catalog) branches(ctx context.Context, code string) (string, map[string]any, error) {
	m, e := c.json(ctx, c.API+"/hyp/hyp-connect/api/getGames?"+url.Values{"launcher_id": {c.Launcher}, "language": {"zh-cn"}}.Encode())
	if e != nil {
		return "", nil, e
	}
	id := ""
	for _, v := range arr(obj(m["data"])["games"]) {
		g := obj(v)
		if strings.Split(str(g["biz"]), "_")[0] == code {
			id = str(g["id"])
			break
		}
	}
	if id == "" {
		return "", nil, fmt.Errorf("官方目录中没有此游戏")
	}
	m, e = c.json(ctx, c.API+"/hyp/hyp-connect/api/getGameBranches?"+url.Values{"launcher_id": {c.Launcher}, "game_ids[]": {id}}.Encode())
	if e != nil {
		return "", nil, e
	}
	for _, v := range arr(obj(m["data"])["game_branches"]) {
		b := obj(v)
		if str(obj(b["game"])["id"]) == id {
			return id, b, nil
		}
	}
	return "", nil, fmt.Errorf("官方版本分支不可用")
}
func flag(v any) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	s := fmt.Sprint(v)
	return s == "true" || s == "yes" || s == "1" || number(v) != 0
}
func decompress(b []byte) ([]byte, error) { return io.ReadAll(zstd.NewReader(bytes.NewReader(b))) }

// Sophon's protobuf schema has just three messages. Decode wire fields directly
// so unknown fields remain forward compatible without generated code/runtime.
type wireField struct {
	tag   int
	value uint64
	data  []byte
}

func wire(b []byte) ([]wireField, error) {
	out := []wireField{}
	for len(b) > 0 {
		k, n := binary.Uvarint(b)
		if n <= 0 || k>>3 == 0 {
			return nil, fmt.Errorf("清单 protobuf 无效")
		}
		b = b[n:]
		f := wireField{tag: int(k >> 3)}
		switch k & 7 {
		case 0:
			v, n := binary.Uvarint(b)
			if n <= 0 {
				return nil, io.ErrUnexpectedEOF
			}
			f.value = v
			b = b[n:]
		case 1:
			if len(b) < 8 {
				return nil, io.ErrUnexpectedEOF
			}
			b = b[8:]
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || l > uint64(len(b)-n) {
				return nil, io.ErrUnexpectedEOF
			}
			b = b[n:]
			f.data = b[:int(l)]
			b = b[int(l):]
		case 5:
			if len(b) < 4 {
				return nil, io.ErrUnexpectedEOF
			}
			b = b[4:]
		default:
			return nil, fmt.Errorf("清单 protobuf wire type 无效")
		}
		out = append(out, f)
	}
	return out, nil
}
func parseManifest(b []byte, category, base, suffix string, compressed bool) ([]Asset, error) {
	fs, e := wire(b)
	if e != nil {
		return nil, e
	}
	assets := []Asset{}
	for _, f := range fs {
		if f.tag != 1 {
			continue
		}
		af, e := wire(f.data)
		if e != nil {
			return nil, e
		}
		a := Asset{Category: category, Chunks: []Chunk{}}
		kind := uint64(0)
		for _, v := range af {
			switch v.tag {
			case 1:
				a.Name = string(v.data)
			case 2:
				cf, e := wire(v.data)
				if e != nil {
					return nil, e
				}
				ch := Chunk{Compressed: compressed}
				for _, w := range cf {
					switch w.tag {
					case 1:
						ch.Name = string(w.data)
					case 2:
						ch.MD5 = string(w.data)
					case 3:
						ch.Offset = w.value
					case 4:
						ch.CompressedSize = w.value
					case 5:
						ch.Size = w.value
					}
				}
				ch.URL = strings.TrimRight(base, "/") + "/" + ch.Name + suffix
				a.Chunks = append(a.Chunks, ch)
			case 3:
				kind = v.value
			case 4:
				a.Size = v.value
			case 5:
				a.MD5 = string(v.data)
			}
		}
		a.Directory = kind != 0 || a.MD5 == ""
		assets = append(assets, a)
	}
	return assets, nil
}
func validateContent(c *Content) error {
	seen := map[string]Asset{}
	assets := make([]Asset, 0, len(c.Assets))
	game := false
	for _, a := range c.Assets {
		if e := relative(a.Name); e != nil {
			return e
		}
		if a.Category == "game" {
			game = true
		}
		if prev, ok := seen[a.Name]; ok && (prev.Size != a.Size || prev.MD5 != a.MD5) {
			return fmt.Errorf("官方清单包含冲突文件")
		}
		if !a.Directory {
			offset := uint64(0)
			for _, ch := range a.Chunks {
				if ch.Offset != offset || ch.Size == 0 || len(ch.MD5) != 32 || strings.ContainsAny(ch.Name, "/\\?") || ch.Size > math.MaxUint64-offset {
					return fmt.Errorf("官方分片布局无效")
				}
				offset += ch.Size
			}
			if offset != a.Size || len(a.MD5) != 32 {
				return fmt.Errorf("官方文件布局无效")
			}
		}
		if _, ok := seen[a.Name]; !ok {
			assets = append(assets, a)
		}
		seen[a.Name] = a
	}
	if !game {
		return fmt.Errorf("官方完整清单缺少本体")
	}
	c.Assets = assets
	return nil
}
func (c Catalog) Content(ctx context.Context, code, version string, pre bool) (Content, error) {
	out := Content{Code: code, Assets: []Asset{}, Categories: []string{}, PreviousAssets: []Asset{}}
	id, b, e := c.branches(ctx, code)
	if e != nil {
		return out, e
	}
	key, branch := "main", "main"
	if pre {
		key = "pre_download"
		branch = "predownload"
	}
	br := obj(b[key])
	tag := version
	if tag == "" {
		tag = str(br["tag"])
	}
	if tag == "" {
		return out, fmt.Errorf("此游戏当前没有预下载版本")
	}
	pkg, ok := br["package_id"].(string)
	if !ok {
		return out, fmt.Errorf("游戏不提供 Sophon 完整清单")
	}
	m, e := c.json(ctx, c.Sophon+"/downloader/sophon_chunk/api/getBuild?"+url.Values{"game_id": {id}, "branch": {branch}, "package_id": {pkg}, "password": {str(br["password"])}, "plat_app": {c.PlatApp}, "tag": {tag}}.Encode())
	if e != nil {
		return out, e
	}
	data := obj(m["data"])
	if str(data["tag"]) != tag {
		return out, fmt.Errorf("官方资源版本与请求版本不一致，未接受清单")
	}
	ms, ok := data["manifests"].([]any)
	if !ok {
		return out, fmt.Errorf("缺少官方资源清单")
	}
	out.Version = tag
	out.Branch = key
	out.BuildID = str(data["build_id"])
	for _, v := range ms {
		m := obj(v)
		category, ok := m["matching_field"].(string)
		if !ok {
			category = "game"
		}
		md, cd := obj(m["manifest_download"]), obj(m["chunk_download"])
		if flag(md["encryption"]) || flag(cd["encryption"]) {
			return out, fmt.Errorf("官方资源采用不支持的加密格式")
		}
		prefix, ok := md["url_prefix"].(string)
		if !ok {
			return out, fmt.Errorf("缺少清单地址")
		}
		manifest := obj(m["manifest"])
		mid, ok := manifest["id"].(string)
		if !ok {
			return out, fmt.Errorf("缺少清单标识")
		}
		raw, e := c.get(ctx, strings.TrimRight(prefix, "/")+"/"+mid+str(md["url_suffix"]))
		if e != nil {
			return out, e
		}
		decoded := raw
		if flag(md["compression"]) {
			decoded, e = decompress(raw)
			if e != nil {
				return out, e
			}
		}
		expected, ok := manifest["checksum"].(string)
		if !ok || !strings.EqualFold(md5sum(decoded), expected) {
			return out, fmt.Errorf("官方清单 MD5 校验失败")
		}
		base, ok := cd["url_prefix"].(string)
		if !ok {
			return out, fmt.Errorf("缺少资源地址")
		}
		assets, e := parseManifest(decoded, category, base, str(cd["url_suffix"]), flag(cd["compression"]))
		if e != nil {
			return out, e
		}
		out.Assets = append(out.Assets, assets...)
		out.Categories = append(out.Categories, category)
	}
	return out, validateContent(&out)
}
