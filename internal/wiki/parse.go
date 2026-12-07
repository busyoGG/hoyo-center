package wiki

import (
	"encoding/json"
	"errors"
	"golang.org/x/net/html"
	"io"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

func safeImage(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	for _, suffix := range []string{"mihoyo.com", "miyoushe.com", "hoyoverse.com", "hoyolab.com"} {
		if h == suffix || strings.HasSuffix(h, "."+suffix) {
			return raw
		}
	}
	return ""
}
func safeLink(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	for _, suffix := range []string{"mihoyo.com", "miyoushe.com"} {
		if h == suffix || strings.HasSuffix(h, "."+suffix) {
			return raw
		}
	}
	return ""
}

// Plain never evaluates HTML. Block separators remain readable in native text.
func Plain(raw string) string {
	root, e := html.Parse(strings.NewReader(raw))
	if e != nil {
		return ""
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "style", "iframe", "video", "audio":
				return
			case "br", "p", "div", "li", "tr", "h1", "h2", "h3", "h4":
				b.WriteByte('\n')
			case "td", "th":
				b.WriteString(" · ")
			}
		}
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for x := n.FirstChild; x != nil; x = x.NextSibling {
			walk(x)
		}
		if n.Type == html.ElementNode && (n.Data == "p" || n.Data == "li" || n.Data == "tr") {
			b.WriteByte('\n')
		}
	}
	walk(root)
	lines := []string{}
	for _, line := range strings.Split(b.String(), "\n") {
		line = strings.Join(strings.Fields(line), " ")
		line = strings.TrimSpace(strings.TrimPrefix(line, "·"))
		if line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}
func (s *Section) add(b Block) {
	b.Title = Plain(b.Title)
	b.Text = Plain(b.Text)
	b.Icon = safeImage(b.Icon)
	b.URL = safeLink(b.URL)
	if b.Title == "" && b.Text == "" && b.Icon == "" {
		return
	}
	if len(s.Blocks) > 0 && s.Blocks[len(s.Blocks)-1] == b {
		return
	}
	s.Blocks = append(s.Blocks, b)
}
func (s *Section) rich(raw string) {
	if strings.TrimSpace(raw) == "" {
		return
	}
	s.add(Block{Text: raw})
	z := html.NewTokenizer(strings.NewReader(raw))
	seen := map[string]bool{}
	for {
		t := z.Next()
		if t == html.ErrorToken {
			if z.Err() != io.EOF {
				return
			}
			break
		}
		if t != html.StartTagToken && t != html.SelfClosingTagToken {
			continue
		}
		tok := z.Token()
		if tok.Data == "script" || tok.Data == "style" {
			continue
		}
		attrs := map[string]string{}
		for _, a := range tok.Attr {
			attrs[a.Key] = a.Val
		}
		if encoded := attrs["data-data"]; encoded != "" {
			if b, e := url.PathUnescape(encoded); e == nil {
				var v any
				if json.Unmarshal([]byte(b), &v) == nil {
					s.structured(v, 0)
				}
			}
		}
		icon := attrs["data-entry-img"]
		if tok.Data == "img" {
			icon = attrs["src"]
		}
		if icon == "" {
			icon = attrs["data-image-url"]
		}
		if icon != "" && !seen[icon] {
			seen[icon] = true
			s.add(Block{Title: attrs["alt"], Icon: icon, EntryID: attrs["data-entry-id"]})
		}
		if tok.Data == "a" {
			if u := safeLink(attrs["href"]); u != "" && !seen[u] {
				seen[u] = true
				s.add(Block{Title: "参考链接", URL: u})
			}
		}
	}
}

var internalKey = regexp.MustCompile(`^(?:[a-zA-Z0-9_]+)$`)

func userText(v string) bool {
	if v == "" || len(v) > 100000 || strings.HasPrefix(v, "http") || strings.HasPrefix(v, "/") {
		return false
	}
	return strings.Contains(v, "<") || !internalKey.MatchString(v)
}
func pick(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v := str(m[k]); v != "" {
			return v
		}
	}
	return ""
}

// Converts semantic fields, not raw JSON keys, into native blocks. Unknown
// template metadata is intentionally omitted and the document is marked partial.
func (s *Section) structured(v any, depth int) {
	if depth > 16 || len(s.Blocks) > 600 {
		return
	}
	switch x := v.(type) {
	case []any:
		for _, v := range x {
			s.structured(v, depth+1)
		}
	case string:
		if strings.Contains(x, "<") {
			s.rich(x)
		} else if userText(x) {
			s.add(Block{Text: x})
		}
	case map[string]any:
		if hidden(x) {
			return
		}
		title := pick(x, "tab_name", "tabName", "title", "nickname", "name", "key", "attribute_name", "moduleName")
		icon := pick(x, "icon", "img", "icon_url", "image", "avatar", "avatar_pc", "avatar_m", "cover")
		id := pick(x, "ep_id", "entry_page_id", "entryId")
		if strings.Contains(title, "默认标题") {
			title = ""
		}
		value := pick(x, "value", "amount", "num", "count")
		if title != "" || safeImage(icon) != "" {
			text := value
			if text != "" && str(x["amount"]) != "" {
				text = "数量 " + text
			}
			heading := pick(x, "tab_name", "tabName") != "" && icon == "" && value == ""
			s.add(Block{Title: title, Text: text, Icon: icon, EntryID: id, Heading: heading})
		}
		for _, side := range []string{"left", "right"} {
			key := str(x[side+"Key"])
			value := str(x[side+"Value"])
			if key != "" || value != "" {
				s.add(Block{Title: key, Text: value})
			}
		}
		// Tables retain headers and row association instead of flattening numeric cells.
		if rows, ok := x["row"].([]any); ok {
			heads := arr(x["header"])
			for _, row := range rows {
				cells := arr(row)
				parts := []string{}
				for i, cell := range cells {
					t := Plain(str(cell))
					if t == "" {
						continue
					}
					if i < len(heads) && Plain(str(heads[i])) != "" {
						t = Plain(str(heads[i])) + "：" + t
					}
					parts = append(parts, t)
				}
				s.add(Block{Text: strings.Join(parts, "\n")})
				for _, cell := range cells {
					if t := str(cell); strings.Contains(t, "<") {
						s.richImages(t)
					}
				}
			}
		}
		for _, k := range []string{"desc", "description", "text", "rich_text", "content", "detail", "intro", "primary_summary", "secondary_summary", "tips", "story", "background", "effect", "skill_desc"} {
			if t := str(x[k]); t != "" {
				s.rich(t)
			}
		}
		if t := str(x["link"]); safeLink(t) != "" {
			s.add(Block{Title: "相关原文", URL: t})
		}
		// Recurse only container data, never generated localization metadata.
		for _, k := range []string{"list", "tables", "attr", "materials", "items", "children", "data", "skills", "talents", "levels", "values", "baseInfo", "attributes", "skillList", "recommend", "skill", "stories", "info", "groups"} {
			child := x[k]
			if child == nil {
				continue
			}
			if k == "data" {
				if t, ok := child.(string); ok {
					var v any
					if json.Unmarshal([]byte(t), &v) == nil {
						s.structured(v, depth+1)
					}
					continue
				}
			}
			if vs, ok := child.([]any); ok && k == "values" {
				parts := []string{}
				for _, v := range vs {
					if t := str(v); t != "" {
						parts = append(parts, t)
					}
				}
				if len(parts) > 0 {
					s.add(Block{Text: strings.Join(parts, " / ")})
					continue
				}
			}
			if k == "attr" {
				if vs, ok := child.([]any); ok {
					for _, v := range vs {
						m := obj(v)
						parts := []string{}
						for _, v := range arr(m["value"]) {
							parts = append(parts, str(v))
						}
						s.add(Block{Title: str(m["key"]), Text: strings.Join(parts, "、")})
					}
					continue
				}
			}
			s.structured(child, depth+1)
		}
	}
}
func (s *Section) richImages(raw string) {
	t := Section{}
	t.rich(raw)
	for _, b := range t.Blocks {
		if b.Icon != "" || b.URL != "" {
			s.add(b)
		}
	}
}
func ParseDocument(data map[string]any) (Document, error) {
	d := Document{Partial: true}
	root := obj(data["page"])
	modern := root != nil
	if !modern {
		root = obj(data["content"])
	}
	if root == nil {
		return d, errors.New("Wiki 词条结构尚未适配")
	}
	d.ID = str(root["id"])
	d.Name = pick(root, "name", "title")
	d.Icon = safeImage(pick(root, "icon_url", "icon"))
	d.Summary = Plain(pick(root, "desc", "summary"))
	d.Author = str(root["author_name"])
	d.Editor = str(root["editor_name"])
	d.Modified = str(root["mtime"])
	if !validID(d.ID) || strings.TrimSpace(d.Name) == "" {
		return d, errors.New("Wiki 词条身份缺失")
	}
	modules := arr(root["modules"])
	if !modern {
		if rpg := obj(root["rpg_new_tmp_content"]); rpg != nil {
			modules = arr(rpg["modules"])
		}
	}
	for _, v := range modules {
		m := obj(v)
		if hidden(m) {
			continue
		}
		sec := Section{Title: str(m["name"])}
		for _, v := range arr(m["components"]) {
			part := obj(v)
			if hidden(part) {
				continue
			}
			var content any
			if json.Unmarshal([]byte(str(part["data"])), &content) == nil {
				sec.structured(content, 0)
			}
		}
		if len(sec.Blocks) > 0 {
			if sec.Title == "" {
				sec.Title = "词条内容"
			}
			d.Sections = append(d.Sections, sec)
		}
	}
	if len(d.Sections) == 0 {
		for _, v := range arr(root["contents"]) {
			m := obj(v)
			sec := Section{Title: str(m["name"])}
			sec.rich(str(m["text"]))
			if len(sec.Blocks) > 0 {
				d.Sections = append(d.Sections, sec)
			}
		}
	}
	if raw := str(root["content"]); raw != "" && len(d.Sections) == 0 {
		sec := Section{Title: "正文"}
		sec.rich(raw)
		if len(sec.Blocks) > 0 {
			d.Sections = append(d.Sections, sec)
		}
	}
	// Never present missing bodies as successful native details.
	if len(d.Sections) == 0 {
		return d, errors.New("此词条暂无可解析的原生正文，请查看来源原文")
	}
	d.Name = strings.TrimFunc(d.Name, unicode.IsSpace)
	return d, nil
}
