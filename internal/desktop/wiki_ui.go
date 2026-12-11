package desktop

import (
	"context"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"github.com/busyoGG/hoyo-center/internal/wiki"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"time"
)

type wikiView struct {
	code, category, query, queryUsed, message, entry string
	directory                                        wiki.Listing
	listing                                          wiki.Listing
	document                                         *wiki.Document
	busy                                             bool
	attempted                                        map[string]bool
	scroll                                           *ui.ScrollState
	expanded                                         map[int]bool
	limits                                           map[int]int
	visible                                          int
	viewportWidth                                    float32
	revision                                         *ui.Signal[int]
}

func (a *App) wikiStore() wiki.Store { return wiki.Store{Root: apppaths.Path("wiki")} }
func (a *App) openWiki(code, query string) {
	if _, ok := wiki.Game(code); !ok {
		return
	}
	a.closeAccount()
	a.closePlaytime()
	a.shaderGame = ""
	a.screenshotGame = ""
	a.diagnostic = nil
	if a.wikiPages == nil {
		a.wikiPages = map[string]*wikiView{}
	}
	v := a.wikiPages[code]
	if v == nil {
		v = &wikiView{code: code, attempted: map[string]bool{}, expanded: map[int]bool{}, limits: map[int]int{}, visible: 24}
		a.wikiPages[code] = v
	}
	a.wikiGame = code
	a.routeChanged()
	if query != "" {
		v.entry = ""
		v.document = nil
		v.query = query
		v.queryUsed = query
		v.listing = wiki.Listing{}
		v.message = ""
		resetDesktopScroll(&v.scroll)
	}
	a.loadWiki(false)
}
func wikiKey(v *wikiView) string {
	if v.entry != "" {
		return "entry/" + v.entry
	}
	if v.queryUsed != "" {
		return "search/" + v.queryUsed
	}
	return "category/" + v.category
}
func (a *App) loadWiki(force bool) {
	code := a.wikiGame
	v := a.wikiPages[code]
	if v == nil || v.busy || a.maintenance || a.restartRequired {
		return
	}
	store := a.wikiStore()
	key := wikiKey(v)
	var updated int64
	if v.entry != "" {
		var doc wiki.Document
		updated, _ = store.Load(code, key, &doc)
		if doc.ID == v.entry {
			v.document = &doc
		}
	}
	directoryUpdated, _ := store.Load(code, "directory", &v.directory)
	if v.category == "" && len(v.directory.Categories) > 0 {
		v.category = v.directory.Categories[0].ID
		key = wikiKey(v)
	}
	if v.entry == "" {
		var ls wiki.Listing
		if stamp, e := store.Load(code, key, &ls); e == nil {
			updated = stamp
			v.listing = ls
		}
	}
	if !force && (v.attempted[key] || (updated > 0 && time.Now().Unix()-updated >= 0 && time.Now().Unix()-updated < int64(wiki.FreshFor.Seconds()))) {
		return
	}
	if !a.running {
		return
	}
	v.attempted[key] = true
	v.busy = true
	v.message = ""
	v.changed()
	category, query, entry := v.category, v.queryUsed, v.entry
	directory := v.directory
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		ctx, cancel := context.WithTimeout(a.accountContext(), 55*time.Second)
		defer cancel()
		client := wiki.Client{}
		var e error
		var ls wiki.Listing
		var doc wiki.Document
		if force || len(directory.Categories) == 0 || time.Now().Unix()-directoryUpdated > int64(wiki.FreshFor.Seconds()) {
			directory, e = client.Directory(ctx, code)
			if e == nil {
				_ = store.Save(code, "directory", directory)
			}
		}
		if e == nil && entry != "" {
			doc, e = client.Detail(ctx, code, entry)
			if e == nil {
				e = store.Save(code, "entry/"+entry, doc)
			}
		} else if e == nil {
			if category == "" && len(directory.Categories) > 0 {
				category = directory.Categories[0].ID
			}
			ls, e = client.List(ctx, code, category, query)
			if e == nil {
				saveKey := "category/" + category
				if query != "" {
					saveKey = "search/" + query
				}
				e = store.Save(code, saveKey, ls)
			}
		}
		a.Update(func() {
			v.busy = false
			v.directory = directory
			v.changed()
			if a.exiting || a.maintenance || a.restartRequired {
				return
			}
			if wikiKey(v) != key {
				return
			}
			if e != nil {
				v.message = "读取未完成：" + e.Error() + "。已有缓存保留，可手动刷新。"
				v.changed()
				return
			}
			v.category = category
			v.attempted[wikiKey(v)] = true
			if entry != "" {
				v.document = &doc
			} else {
				v.listing = ls
				v.visible = 24
			}
			v.changed()
		})
	}()
}
func (v *wikiView) changed() {
	if v.revision != nil {
		v.revision.Set(v.revision.Peek() + 1)
	}
}

func (a *App) wikiChoose(id string) {
	v := a.wikiPages[a.wikiGame]
	if v == nil || v.busy {
		return
	}
	v.entry = id
	v.changed()
	v.document = nil
	v.message = ""
	v.expanded = map[int]bool{0: true}
	v.limits = map[int]int{}
	resetDesktopScroll(&v.scroll)
	a.loadWiki(false)
}
func (a *App) renderWiki(code string) bool {
	c := ui.Current()
	if a.wikiGame != code {
		return false
	}
	v := a.wikiPages[code]
	if v == nil {
		return false
	}
	if v.revision == nil {
		v.revision = ui.NewSignal(0)
	}
	source, _ := wiki.Game(code)
	query := ui.NewSignal(v.query)
	ui.Column().Key("wiki/"+code).Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			featureButton("‹ 返回游戏详情").Style(s.Padding(8, 12), s.Radius(14)).OnClick(func() {
				a.wikiGame = ""
				a.routeChanged()
			})
			ui.Show(func() bool { _ = v.revision.Get(); return v.entry != "" }, func() {
				featureButton("返回词条列表").Disabled(func() bool { _ = v.revision.Get(); return v.busy }).Style(s.Padding(8, 12), s.Radius(14)).OnClick(func() {
					v.entry = ""
					v.document = nil
					v.message = ""
					resetDesktopScroll(&v.scroll)
					a.loadWiki(false)
					v.changed()
				})
			})
		})
		featureHeading("游戏 Wiki", source.Title+" · 米游社社区共建资料 · 无需登录")
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(query).Placeholder("搜索角色、装备、材料…").Label("搜索 Wiki").Style(s.Grow(1), s.MinWidth(180), s.Radius(12)).OnChange(func() { v.query = query.Peek() })
			featureButton("搜索词条").Disabled(func() bool { _ = v.revision.Get(); return v.busy || strings.TrimSpace(query.Get()) == "" }).Style(s.Padding(9, 14), s.Radius(12)).OnClick(func() {
				v.entry = ""
				v.document = nil
				v.queryUsed = strings.TrimSpace(v.query)
				v.listing = wiki.Listing{}
				v.message = ""
				resetDesktopScroll(&v.scroll)
				v.changed()
				a.loadWiki(false)
			})
			featureButton("刷新 Wiki").Disabled(func() bool { _ = v.revision.Get(); return v.busy }).Style(s.Padding(9, 14), s.Radius(12)).OnClick(func() {
				a.loadWiki(true)
			})
			featureButton("来源原文 ↗").Style(s.Padding(9, 14), s.Radius(12)).OnClick(func() {
				c.OpenURL(wiki.Original(code, v.entry))
			})
		})
		ui.Show(func() bool { _ = v.revision.Get(); return v.busy }, func() {
			ui.Text("正在读取公开 Wiki…").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(func() bool { _ = v.revision.Get(); return v.message != "" }, func() {
			ui.Text(func() string { _ = v.revision.Get(); return v.message }).Style(s.FontSize(12), s.TextColor(s.Palette.Warning))
		})
		desktopScroll(&v.scroll).Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Dynamic(func() {
				_ = v.revision.Get()
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					if v.entry != "" {
						a.renderWikiDocument(v)
						return
					}
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(7)).Children(func() {
						for _, cat := range v.directory.Categories {
							b := ui.Button(cat.Name).Style(s.FontSize(12), s.Padding(7, 11), s.Radius(11)).Disabled(v.busy)
							if cat.ID == v.category && v.queryUsed == "" {
								b.Style(s.Background(s.Palette.Accent.Alpha(.14)), s.TextColor(s.Palette.Accent))
							}
							b.OnClick(func() {
								v.category = cat.ID
								v.listing = wiki.Listing{}
								v.query = ""
								query.Set("")
								v.queryUsed = ""
								v.message = ""
								resetDesktopScroll(&v.scroll)
								v.changed()
								a.loadWiki(false)
							})
						}
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						title := "词条目录"
						if v.queryUsed != "" {
							title = "搜索 · " + v.queryUsed
						} else {
							for _, cat := range v.directory.Categories {
								if cat.ID == v.category {
									title = cat.Name
								}
							}
						}
						ui.Text(title).Style(s.FontSize(19), s.FontWeight(s.Bold), s.Grow(1))
						ui.Textf("本次返回 %d 项", len(v.listing.Entries)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
					if !source.Detail {
						ui.Text("此游戏的正文接口暂时受限；目录可用，点击条目查看来源原文。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					}
					limit := v.visible
					if limit > len(v.listing.Entries) {
						limit = len(v.listing.Entries)
					}
					wikiGrid(&v.viewportWidth).Children(func() {
						for _, item := range v.listing.Entries[:limit] {
							b := ui.ButtonBase().Key("wiki-entry/"+item.ID).Style(s.Width(s.Fill), s.MinWidth(0), s.Height(94), s.Padding(12), s.Radius(16), s.Background(s.Palette.Surface)).Disabled(v.busy).Label(item.Name)
							b.Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
									a.profileArtwork(item.Icon, item.Name, 54)
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
										ui.Text(item.Name).Style(s.FontSize(14), s.FontWeight(s.Bold))
										ui.Text("查看词条 ›").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
									})
								})
							})
							b.OnClick(func() {
								if source.Detail {
									a.wikiChoose(item.ID)
								} else {
									c.OpenURL(wiki.Original(code, item.ID))
								}
							})
						}
					})
					if limit < len(v.listing.Entries) {
						featureButton("显示更多词条").OnClick(func() {
							v.visible += 24
							v.changed()
						})
					}
					if limit == 0 && !v.busy {
						ui.Text("暂无词条。可选择分类、输入关键词或刷新来源。").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
					}
					if v.listing.Updated > 0 {
						ui.Text("查询于 "+time.Unix(v.listing.Updated, 0).Format("01-02 15:04")+" · 本地缓存 24 小时后再次使用时检查更新").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					}
				})
			})
		})
	})
	return true
}
func (a *App) renderWikiDocument(v *wikiView) {
	doc := v.document
	if doc == nil {
		if !v.busy {
			ui.Text("暂无可用正文；可刷新或打开来源原文。").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		}
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Padding(14), s.Radius(16), s.Background(s.Palette.Surface), s.Align(s.Center)).Children(func() {
		a.profileArtwork(doc.Icon, doc.Name, 56)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(doc.Name).Style(s.FontSize(22), s.FontWeight(s.Bold))
			ui.Text(doc.Summary).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
	})
	caption := "查询于 " + time.Unix(doc.Updated, 0).Format("2006-01-02 15:04")
	if doc.Modified != "" {
		caption += " · 来源更新 " + doc.Modified
	}
	if doc.Author != "" {
		caption += " · 作者 " + doc.Author
	}
	if doc.Editor != "" {
		caption += " · 编辑 " + doc.Editor
	}
	ui.Text(caption).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	ui.Text("原生阅读版 · 展示可解析内容；部分图表、交互、视频及复杂模板未完整支持，请以来源原文为准。").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	for i, section := range doc.Sections {
		ui.Column().Key(fmt.Sprintf("wiki-panel-%d", i)).Style(s.Width(s.Fill), s.Padding(14), s.Gap(10), s.Radius(16), s.Background(s.Palette.Surface)).Children(func() {
			title := section.Title
			if title == "" {
				title = "词条内容"
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(3), s.Height(19), s.Radius(2), s.Background(s.Palette.Accent))
				ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0))
				marker := "展开 +"
				if v.expanded[i] {
					marker = "收起 −"
				}
				ui.Button(marker).Key(fmt.Sprintf("wiki-section-%d", i)).Label(title+" · "+marker).Style(s.FontSize(11), s.Padding(6, 10), s.Radius(10)).OnClick(func() {
					v.expanded[i] = !v.expanded[i]
					v.changed()
				})
			})
			if !v.expanded[i] {
				return
			}
			limit := v.limits[i]
			if limit == 0 {
				limit = 24
			}
			limit = min(limit, len(section.Blocks))
			blocks := section.Blocks[:limit]
			run := 0
			for n := 0; n < len(blocks); {
				block := blocks[n]
				if block.Title == doc.Name && block.Text == "" {
					n++
					continue
				}
				if block.Heading {
					ui.Text(block.Title).Style(s.Width(s.Fill), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent), s.Padding(3, 0))
					n++
					continue
				}
				if !wikiCompactBlock(block) {
					a.renderWikiProse(block)
					n++
					continue
				}
				first := n
				attributes := block.Icon == ""
				for n < len(blocks) && wikiCompactBlock(blocks[n]) && (blocks[n].Icon == "") == attributes {
					n++
				}
				group := blocks[first:n]
				run++
				a.renderWikiFacts(group, fmt.Sprintf("wiki-facts-%d-%d", i, run), attributes)
			}
			if limit < len(section.Blocks) {
				ui.Button("显示本节更多内容").Key(fmt.Sprintf("wiki-more-%d", i)).Style(s.Width(s.Fill), s.FontSize(12), s.Padding(9, 14), s.Radius(12)).OnClick(func() {
					v.limits[i] = limit + 24
					v.changed()
				})
			}
		})
	}
}

func wikiCompactBlock(b wiki.Block) bool {
	return !b.Heading && len([]rune(b.Text)) <= 52 && len([]rune(b.Title)) <= 32 && !strings.Contains(b.Text, "\n") && b.URL == ""
}

// Attributes share one surface; illustrated materials keep their own cards.
func (a *App) renderWikiFacts(blocks []wiki.Block, key string, attributes bool) {
	render := func() {
		grid := ui.Box().Key(key).Style(s.Width(s.Fill), s.Gap(8))
		size := grid.Size()
		minimum := float32(218)
		if attributes {
			minimum = 260
		}
		grid.Style(s.Columns(func() s.TrackList { return s.Repeat(max(1, int((size.Get().Width+8)/minimum)), s.Fr(1)) })).Children(func() {
			for _, b := range blocks {
				if !attributes {
					a.renderWikiFact(b)
					continue
				}
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(34), s.Gap(12), s.Padding(5, 8), s.Align(s.Center)).Children(func() {
					ui.Text(b.Title).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(b.Text).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Bold))
				})
			}
		})
	}
	if attributes {
		ui.Column().Style(s.Width(s.Fill), s.Padding(8), s.Radius(12), s.Background(s.Palette.Background)).Children(render)
	} else {
		render()
	}
}

// Stable grid width and identical height: the final row never stretches.
func (a *App) renderWikiFact(b wiki.Block) {
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(76), s.Padding(10), s.Gap(10), s.Radius(12), s.Background(s.Palette.Background), s.Align(s.Center)).Children(func() {
		if b.Icon != "" {
			a.profileArtwork(b.Icon, b.Title, 36)
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			if b.Title != "" {
				ui.Text(b.Title).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}
			if b.Text != "" {
				if quantity, ok := strings.CutPrefix(b.Text, "数量 "); ok {
					ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
						ui.Text("×").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						ui.Text(quantity).Style(s.FontSize(18), s.FontWeight(s.Bold))
					})
				} else {
					ui.Text(b.Text).Style(s.FontSize(14), s.FontWeight(s.Bold))
				}
			}
		})
	})
}
func (a *App) renderWikiProse(b wiki.Block) {
	c := ui.Current()
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12), s.Radius(12), s.Background(s.Palette.Background)).Children(func() {
		if b.Title != "" {
			ui.Text(b.Title).Style(s.FontSize(14), s.FontWeight(s.Bold))
		}
		if b.Icon != "" {
			a.profileArtwork(b.Icon, b.Title, 64)
		}
		if b.Text != "" {
			text := b.Text
			if len([]rune(text)) > 6000 {
				text = string([]rune(text)[:6000]) + "…（其余请查看原文）"
			}
			ui.Text(text).Style(s.FontSize(13))
		}
		if b.URL != "" {
			ui.Button("打开参考来源 ↗").Style(s.FontSize(11), s.Padding(6, 10), s.Radius(10)).OnClick(func() {
				c.OpenURL(b.URL)
			})
		}
	})
}

func wikiGrid(_ *float32) ui.Element {
	grid := ui.Box().Key("wiki-entry-grid").Style(s.Width(s.Fill), s.Gap(10))
	size := grid.Size()
	return grid.Style(s.Columns(func() s.TrackList { return s.Repeat(max(1, int((size.Get().Width+10)/230)), s.Fr(1)) }))
}
