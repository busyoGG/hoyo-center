package desktop

import (
	"context"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"github.com/busyoGG/hoyo-center/internal/wiki"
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
	scroll                                           ui.ScrollState
	expanded                                         map[int]bool
	limits                                           map[int]int
	visible                                          int
	viewportWidth                                    float32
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
	if query != "" {
		v.entry = ""
		v.document = nil
		v.query = query
		v.queryUsed = query
		v.listing = wiki.Listing{}
		v.message = ""
		v.scroll = ui.ScrollState{}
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
			if a.exiting || a.maintenance || a.restartRequired {
				return
			}
			if wikiKey(v) != key {
				return
			}
			if e != nil {
				v.message = "读取未完成：" + e.Error() + "。已有缓存保留，可手动刷新。"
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
		})
	}()
}
func (a *App) wikiChoose(id string) {
	v := a.wikiPages[a.wikiGame]
	if v == nil || v.busy {
		return
	}
	v.entry = id
	v.document = nil
	v.message = ""
	v.expanded = map[int]bool{0: true}
	v.limits = map[int]int{}
	v.scroll = ui.ScrollState{}
	a.loadWiki(false)
}
func (a *App) renderWiki(c *ui.Context, code string) bool {
	if a.wikiGame != code {
		return false
	}
	v := a.wikiPages[code]
	if v == nil {
		return false
	}
	source, _ := wiki.Game(code)
	ui.Column(c).Key("wiki/" + code).Fill().Padding(20).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			if featureButton(c, "‹ 返回游戏详情").Padding(8, 12).Radius(14).Clicked() {
				a.wikiGame = ""
			}
			if v.entry != "" {
				if featureButton(c, "返回词条列表").Disabled(v.busy).Padding(8, 12).Radius(14).Clicked() {
					v.entry = ""
					v.document = nil
					v.message = ""
					v.scroll = ui.ScrollState{}
					a.loadWiki(false)
				}
			}
		})
		featureHeading(c, "游戏 Wiki", source.Title+" · 米游社社区共建资料 · 无需登录")
		ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &v.query).Label("搜索 Wiki").Placeholder("搜索角色、装备、材料…").Grow(1).MinWidth(180).Radius(12)
			if featureButton(c, "搜索词条").Disabled(v.busy || strings.TrimSpace(v.query) == "").Padding(9, 14).Radius(12).Clicked() {
				v.entry = ""
				v.document = nil
				v.queryUsed = strings.TrimSpace(v.query)
				v.listing = wiki.Listing{}
				v.message = ""
				v.scroll = ui.ScrollState{}
				a.loadWiki(false)
			}
			if featureButton(c, "刷新 Wiki").Disabled(v.busy).Padding(9, 14).Radius(12).Clicked() {
				a.loadWiki(true)
			}
			if featureButton(c, "来源原文 ↗").Padding(9, 14).Radius(12).Clicked() {
				c.OpenURL(wiki.Original(code, v.entry))
			}
		})
		if v.busy {
			ui.Text(c, "正在读取公开 Wiki…").FontSize(12).TextColor(c.Theme().TextMuted)
		}
		if v.message != "" {
			ui.Text(c, v.message).FontSize(12).TextColor(c.Theme().Warning).Wrap()
		}
		desktopScroll(c, &v.scroll).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				if v.entry != "" {
					a.renderWikiDocument(c, v)
					return
				}
				ui.Row(c).FillWidth().Wrap().Gap(7).Children(func() {
					for _, cat := range v.directory.Categories {
						b := ui.Button(c, cat.Name).FontSize(12).Padding(7, 11).Radius(11).Disabled(v.busy)
						if cat.ID == v.category && v.queryUsed == "" {
							b.Background(c.Theme().Accent.Alpha(.14)).TextColor(c.Theme().Accent)
						}
						if b.Clicked() {
							v.category = cat.ID
							v.listing = wiki.Listing{}
							v.query = ""
							v.queryUsed = ""
							v.message = ""
							v.scroll = ui.ScrollState{}
							a.loadWiki(false)
						}
					}
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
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
					ui.Text(c, title).FontSize(19).Bold().Grow(1)
					ui.Text(c, fmt.Sprintf("本次返回 %d 项", len(v.listing.Entries))).FontSize(11).TextColor(c.Theme().TextMuted)
				})
				if !source.Detail {
					ui.Text(c, "此游戏的正文接口暂时受限；目录可用，点击条目查看来源原文。").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
				}
				limit := v.visible
				if limit > len(v.listing.Entries) {
					limit = len(v.listing.Entries)
				}
				wikiGrid(c, &v.viewportWidth).Children(func() {
					for _, item := range v.listing.Entries[:limit] {
						b := ui.ButtonBase(c.Key("wiki-entry/" + item.ID)).FillWidth().MinWidth(0).Height(94).Padding(12).Radius(16).Background(c.Theme().Surface).Disabled(v.busy).Label(item.Name)
						b.Children(func() {
							ui.Row(c).Fill().Gap(12).AlignItems(ui.Center).Children(func() {
								a.profileArtwork(c, item.Icon, item.Name, 54)
								ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
									ui.Text(c, item.Name).FontSize(14).Bold().Wrap()
									ui.Text(c, "查看词条 ›").FontSize(11).TextColor(c.Theme().TextMuted)
								})
							})
						})
						if b.Clicked() {
							if source.Detail {
								a.wikiChoose(item.ID)
							} else {
								c.OpenURL(wiki.Original(code, item.ID))
							}
						}
					}
				})
				if limit < len(v.listing.Entries) {
					if featureButton(c, "显示更多词条").Clicked() {
						v.visible += 24
					}
				}
				if limit == 0 && !v.busy {
					ui.Text(c, "暂无词条。可选择分类、输入关键词或刷新来源。").FontSize(13).TextColor(c.Theme().TextMuted).Wrap()
				}
				if v.listing.Updated > 0 {
					ui.Text(c, "查询于 "+time.Unix(v.listing.Updated, 0).Format("01-02 15:04")+" · 本地缓存 24 小时后再次使用时检查更新").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
				}
			})
		})
	})
	return true
}
func (a *App) renderWikiDocument(c *ui.Context, v *wikiView) {
	doc := v.document
	if doc == nil {
		if !v.busy {
			ui.Text(c, "暂无可用正文；可刷新或打开来源原文。").FontSize(13).TextColor(c.Theme().TextMuted)
		}
		return
	}
	ui.Row(c).FillWidth().Gap(12).Padding(14).Radius(16).Background(c.Theme().Surface).AlignItems(ui.Center).Children(func() {
		a.profileArtwork(c, doc.Icon, doc.Name, 56)
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, doc.Name).FontSize(22).Bold().Wrap()
			ui.Text(c, doc.Summary).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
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
	ui.Text(c, caption).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
	ui.Text(c, "原生阅读版 · 展示可解析内容；部分图表、交互、视频及复杂模板未完整支持，请以来源原文为准。").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
	for i, section := range doc.Sections {
		ui.Column(c).Key(fmt.Sprintf("wiki-panel-%d", i)).FillWidth().Padding(14).Gap(10).Radius(16).Background(c.Theme().Surface).Children(func() {
			title := section.Title
			if title == "" {
				title = "词条内容"
			}
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(3).Height(19).Radius(2).Background(c.Theme().Accent)
				ui.Text(c, title).FontSize(15).Bold().Grow(1).MinWidth(0).Wrap()
				marker := "展开 +"
				if v.expanded[i] {
					marker = "收起 −"
				}
				if ui.Button(c.Key(fmt.Sprintf("wiki-section-%d", i)), marker).Label(title+" · "+marker).FontSize(11).Padding(6, 10).Radius(10).Clicked() {
					v.expanded[i] = !v.expanded[i]
				}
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
					ui.Text(c, block.Title).FillWidth().FontSize(13).Bold().TextColor(c.Theme().Accent).Padding(3, 0)
					n++
					continue
				}
				if !wikiCompactBlock(block) {
					a.renderWikiProse(c, block)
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
				a.renderWikiFacts(c, group, fmt.Sprintf("wiki-facts-%d-%d", i, run), attributes)
			}
			if limit < len(section.Blocks) {
				if ui.Button(c.Key(fmt.Sprintf("wiki-more-%d", i)), "显示本节更多内容").FillWidth().FontSize(12).Padding(9, 14).Radius(12).Clicked() {
					v.limits[i] = limit + 24
				}
			}
		})
	}
}

func wikiCompactBlock(b wiki.Block) bool {
	return !b.Heading && len([]rune(b.Text)) <= 52 && len([]rune(b.Title)) <= 32 && !strings.Contains(b.Text, "\n") && b.URL == ""
}

// Attributes share one surface; illustrated materials keep their own cards.
func (a *App) renderWikiFacts(c *ui.Context, blocks []wiki.Block, key string, attributes bool) {
	render := func() {
		grid := ui.Grid(c.Key(key)).FillWidth().Gap(8)
		width := grid.LayoutBounds().W
		window, _ := c.Size()
		viewport := ui.Local(grid, "viewport-width", func() float32 { return 0 })
		if width <= 0 || *viewport != window {
			*viewport = window
			c.AnimationFrame()
		}
		minimum := float32(218)
		if attributes {
			minimum = 260
		}
		grid.Columns(max(1, int((width+8)/minimum))).Children(func() {
			for _, b := range blocks {
				if !attributes {
					a.renderWikiFact(c, b)
					continue
				}
				ui.Row(c).FillWidth().MinWidth(0).MinHeight(34).Gap(12).Padding(5, 8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, b.Title).Grow(1).Basis(0).MinWidth(0).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
					ui.Text(c, b.Text).Grow(1).Basis(0).MinWidth(0).FontSize(13).Bold().Wrap()
				})
			}
		})
	}
	if attributes {
		ui.Column(c).FillWidth().Padding(8).Radius(12).Background(c.Theme().Background).Children(render)
	} else {
		render()
	}
}

// Stable grid width and identical height: the final row never stretches.
func (a *App) renderWikiFact(c *ui.Context, b wiki.Block) {
	ui.Row(c).FillWidth().MinWidth(0).Height(76).Padding(10).Gap(10).Radius(12).Background(c.Theme().Background).AlignItems(ui.Center).Children(func() {
		if b.Icon != "" {
			a.profileArtwork(c, b.Icon, b.Title, 36)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			if b.Title != "" {
				ui.Text(c, b.Title).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
			}
			if b.Text != "" {
				if quantity, ok := strings.CutPrefix(b.Text, "数量 "); ok {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "×").FontSize(12).TextColor(c.Theme().TextMuted)
						ui.Text(c, quantity).FontSize(18).Bold()
					})
				} else {
					ui.Text(c, b.Text).FontSize(14).Bold().Wrap()
				}
			}
		})
	})
}
func (a *App) renderWikiProse(c *ui.Context, b wiki.Block) {
	ui.Column(c).FillWidth().Gap(8).Padding(12).Radius(12).Background(c.Theme().Background).Children(func() {
		if b.Title != "" {
			ui.Text(c, b.Title).FontSize(14).Bold().Wrap()
		}
		if b.Icon != "" {
			a.profileArtwork(c, b.Icon, b.Title, 64)
		}
		if b.Text != "" {
			text := b.Text
			if len([]rune(text)) > 6000 {
				text = string([]rune(text)[:6000]) + "…（其余请查看原文）"
			}
			ui.Text(c, text).FontSize(13).Wrap()
		}
		if b.URL != "" {
			if ui.Button(c, "打开参考来源 ↗").FontSize(11).Padding(6, 10).Radius(10).Clicked() {
				c.OpenURL(b.URL)
			}
		}
	})
}

func wikiGrid(c *ui.Context, width *float32) ui.Element {
	grid := ui.Grid(c.Key("wiki-entry-grid")).FillWidth().Gap(10)
	actual := grid.LayoutBounds().W
	window, _ := c.Size()
	if actual <= 0 || *width != window {
		*width = window
		c.AnimationFrame()
	}
	return grid.Columns(max(1, int((actual+10)/230)))
}
