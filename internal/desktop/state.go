package desktop

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/updater"
	"github.com/egoist/mygo/ui"
)

// Wire events are decoded by their documented JSON names, keeping UI state
// independent of optional-field representations used by the updater.
type event struct {
	Kind                 string         `json:"type"`
	Games                []updater.Game `json:"games"`
	UserMessage          string         `json:"user_message"`
	OK                   *bool          `json:"ok"`
	Release, Predownload *updater.Availability
	CachePending         bool   `json:"cache_pending"`
	RepairNeeded         bool   `json:"repair_needed"`
	Phase                string `json:"phase"`
	Completed, Total     uint64
	Unit                 string  `json:"unit"`
	SpeedBPS             float64 `json:"speed_bps"`
	ReusedBytes          uint64  `json:"reused_bytes"`
	Code                 string  `json:"code"`
	PlanID               string  `json:"plan_id"`
	PlanDigest           string  `json:"plan_digest"`
	Version, Target      string
	Categories           json.RawMessage `json:"categories"`
	Space                json.RawMessage `json:"space_by_fs"`
	State                string          `json:"state"`
	RetryAction          string          `json:"retry_action"`
}

func decodeEvent(e updater.Event) event {
	b, _ := json.Marshal(e)
	var v event
	_ = json.Unmarshal(b, &v)
	return v
}
func yes(v *bool) bool { return v != nil && *v }

type page struct {
	Busy, Querying, Reading, Picking    bool
	Active, Status, Completion, Confirm string
	Release, Predownload                *updater.Availability
	Progress                            *progress
	RepairReady                         bool
	RepairSummary                       string
	Plan                                *installPlan
	InstallState, Retry                 string
	Epoch, QueryEpoch                   uint64
	Refresh                             bool
	Scroll                              *ui.ScrollState
}
type installPlan struct {
	Code, ID, Digest, Version, Target string
	Categories, Space                 json.RawMessage
}

func planFrom(e event) *installPlan {
	if e.Code == "" || e.PlanID == "" || e.PlanDigest == "" || e.Version == "" || e.Target == "" {
		return nil
	}
	return &installPlan{e.Code, e.PlanID, e.PlanDigest, e.Version, e.Target, e.Categories, e.Space}
}
func present(v json.RawMessage) bool { return len(v) > 0 && string(v) != "null" }
func (p *installPlan) matches(e event) bool {
	return p != nil && p.Code == e.Code && p.ID == e.PlanID && p.Digest == e.PlanDigest
}
func (p *installPlan) summary() string {
	var categories []json.RawMessage
	_ = json.Unmarshal(p.Categories, &categories)
	names := []string{}
	for _, raw := range categories {
		var name string
		if json.Unmarshal(raw, &name) != nil {
			var v struct {
				Field string `json:"matching_field"`
			}
			_ = json.Unmarshal(raw, &v)
			name = v.Field
		}
		switch name {
		case "game":
			name = "游戏本体"
		case "zh-cn":
			name = "中文语音"
		case "en-us":
			name = "英语语音"
		case "ja-jp":
			name = "日语语音"
		case "ko-kr":
			name = "韩语语音"
		default:
			name = "其他官方资源"
		}
		names = append(names, name)
	}
	content := "恢复记录未提供分类；执行前会重新核对原计划"
	if len(names) > 0 {
		content = strings.Join(names, "、")
	}
	var spaces []map[string]json.RawMessage
	_ = json.Unmarshal(p.Space, &spaces)
	details := []string{}
	for i, s := range spaces {
		read := func(k string) string { var n float64; _ = json.Unmarshal(s[k], &n); return formatBytes(n) }
		details = append(details, fmt.Sprintf("存储位置 %d：网络 %s · 安装 %s · 缓存 %s · 额外峰值 %s · 可用 %s", i+1, read("network_bytes"), read("installed_bytes"), read("cache_bytes"), read("additional_peak_bytes"), read("available_bytes")))
	}
	if len(details) == 0 {
		details = append(details, "恢复记录未提供空间明细；执行前会重新检查")
	}
	return fmt.Sprintf("目标版本 %s\n安装到 %s\n安装内容（含全部音频）：%s\n%s", p.Version, p.Target, content, strings.Join(details, "\n"))
}
func installTerminal(op, code string, p *installPlan, events []event) (event, bool) {
	if len(events) != 1 {
		return event{}, false
	}
	e := events[0]
	valid := e.Code == code
	switch op {
	case "install-preview":
		valid = valid && (e.Kind == "install_plan" || e.Kind == "install_unavailable")
	case "install-status":
		valid = valid && e.Kind == "install_state"
	default:
		valid = valid && e.Kind == "install_result" && p.matches(e) && e.OK != nil && e.State != ""
	}
	if yes(e.OK) && e.State != "registered" {
		valid = false
	}
	if e.Kind == "install_plan" && (planFrom(e) == nil || !present(e.Categories) || !present(e.Space)) {
		valid = false
	}
	return e, valid
}

type progress struct {
	Phase, Unit              string
	Completed, Total, Reused uint64
	Speed                    float64
	Received                 time.Time
	Activity                 *progress
}

func progressFrom(e event) *progress {
	if !strings.Contains("|prepare|download|verify|install|repair|", "|"+e.Phase+"|") || (e.Unit != "bytes" && e.Unit != "chunks") || (e.Total > 0 && e.Completed > e.Total) || math.IsNaN(e.SpeedBPS) || math.IsInf(e.SpeedBPS, 0) || e.SpeedBPS < 0 || e.ReusedBytes > e.Completed {
		return nil
	}
	return &progress{Phase: e.Phase, Unit: e.Unit, Completed: e.Completed, Total: e.Total, Reused: e.ReusedBytes, Speed: e.SpeedBPS, Received: time.Now()}
}
func mergeProgress(old, next *progress) *progress {
	if next == nil {
		return old
	}
	if old != nil {
		if next.Phase == "download" && next.Total > 0 && next.Completed == next.Total {
			if old.Phase == "install" || old.Phase == "verify" || old.Phase == "repair" {
				return old
			}
			if old.Activity != nil {
				return old.Activity
			}
		}
		if old.Phase == "download" && next.Phase != "download" && (old.Total == 0 || old.Completed < old.Total) {
			old.Activity = next
			return old
		}
	}
	return next
}
func (p *progress) visible() *progress {
	if p.Activity != nil {
		return p.Activity
	}
	return p
}
func (p *progress) fraction() float64 {
	if p.Total == 0 || p.Unit != "bytes" {
		return 0
	}
	return float64(p.Completed) / float64(p.Total)
}
func (p *progress) label(now time.Time) string {
	phase := map[string]string{"prepare": "正在准备资源", "download": "正在下载", "verify": "正在校验资源", "install": "正在安装更新", "repair": "正在修复游戏文件"}[p.Phase]
	if p.Unit != "bytes" {
		return phase + "…"
	}
	detail := fmt.Sprintf("已获取 %s · 总大小待确认", formatBytes(float64(p.Completed)))
	if p.Total > 0 {
		detail = fmt.Sprintf("%.1f%% · %s / %s", p.fraction()*100, formatBytes(float64(p.Completed)), formatBytes(float64(p.Total)))
	}
	if p.Phase == "download" {
		speed := p.Speed
		if now.Sub(p.Received) > time.Second || p.Activity != nil {
			speed = 0
		}
		detail += " · " + formatBytes(speed) + "/s"
	}
	if p.Reused > 0 {
		detail += " · 缓存复用 " + formatBytes(float64(p.Reused))
	}
	return phase + " " + detail
}
func formatBytes(n float64) string {
	unit := "B"
	for _, u := range []string{"KiB", "MiB", "GiB", "TiB"} {
		if n < 1024 {
			break
		}
		n /= 1024
		unit = u
	}
	return fmt.Sprintf("%.1f %s", n, unit)
}
func (a *App) page(code string) *page {
	if p := a.pages[code]; p != nil {
		return p
	}
	p := &page{}
	a.pages[code] = p
	return p
}
func (a *App) game(code string) *updater.Game {
	for i := range a.Games {
		if a.Games[i].Code == code {
			return &a.Games[i]
		}
	}
	return nil
}
func (a *App) Busy(code string) bool { p := a.page(code); return p.Busy || p.Reading }
func (a *App) writing() bool {
	for _, p := range a.pages {
		if p.Busy && mutating(p.Active) {
			return true
		}
	}
	return false
}
func mutating(op string) bool {
	switch op {
	case "apply", "predownload", "repair-check", "repair-apply", "install-apply", "install-retry", "set-path":
		return true
	}
	return false
}
func (a *App) canPath(code string) bool {
	p := a.page(code)
	if p.Busy || p.Reading || p.Picking || (a.Blocked != nil && a.Blocked(code)) {
		return false
	}
	for _, s := range a.pages {
		if s.Picking || (s.Busy && (s.Active == "set-path" || s.Active == "install-apply" || s.Active == "install-retry")) {
			return false
		}
	}
	return code != ""
}
func (a *App) can(code, op string) bool {
	if code == "" {
		return false
	}
	p := a.page(code)
	g := a.game(code)
	if a.Blocked != nil && a.Blocked(code) && op != "availability" && op != "predownload" && op != "precheck" && op != "install-status" && op != "install-preview" {
		return false
	}
	if op == "availability" {
		return !p.Querying
	}
	if op == "set-path" {
		return a.canPath(code)
	}
	if p.Busy || p.Picking {
		return false
	}
	if op == "install-status" {
		return !p.Reading
	}
	if op == "install-preview" {
		return !p.Reading && (g == nil || g.InstallSupport == nil || g.InstallSupport.Available)
	}
	if p.Reading {
		return false
	}
	if mutating(op) && a.writing() {
		return false
	}
	switch op {
	case "check", "apply":
		return g != nil && g.Error == "" && p.Release != nil && p.Release.Available
	case "precheck", "predownload":
		return p.Predownload != nil && p.Predownload.Available
	case "repair-check", "repair-apply":
		return g != nil && g.Error == "" && g.Dir != "" && g.Version != "" && (op != "repair-apply" || p.RepairReady)
	case "install-apply":
		return !p.Querying && p.Plan != nil && present(p.Plan.Categories) && present(p.Plan.Space) && (p.InstallState == "" || p.InstallState == "planned")
	case "install-retry":
		return !p.Querying && p.Plan != nil && (p.Retry == "download" || p.Retry == "verify" || p.Retry == "publish" || p.Retry == "register")
	}
	return false
}
