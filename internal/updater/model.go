// Package updater implements the native desktop resource updater.
package updater

import "encoding/json"

type Command struct {
	Operation  string `json:"operation"`
	Code       string `json:"code"`
	Path       string `json:"path"`
	PlanID     string `json:"plan_id"`
	PlanDigest string `json:"plan_digest"`
}
type Availability struct {
	Available     bool   `json:"available"`
	Version       string `json:"version"`
	Title         string `json:"title"`
	Reason        string `json:"reason"`
	CacheComplete *bool  `json:"cache_complete"`
}
type Game struct {
	Code           string        `json:"code"`
	Name           string        `json:"name"`
	Version        string        `json:"version"`
	Error          string        `json:"error"`
	Dir            string        `json:"dir"`
	InstallSupport *Availability `json:"install_support"`
}
type Event struct {
	Kind         string        `json:"type"`
	Games        []Game        `json:"games"`
	UserMessage  string        `json:"user_message"`
	OK           *bool         `json:"ok"`
	Release      *Availability `json:"release"`
	Predownload  *Availability `json:"predownload"`
	CachePending *bool         `json:"cache_pending"`
	RepairNeeded *bool         `json:"repair_needed"`
	Phase        string        `json:"phase"`
	Completed    uint64        `json:"completed"`
	Total        uint64        `json:"total"`
	Unit         string        `json:"unit"`
	SpeedBPS     float64       `json:"speed_bps"`
	ReusedBytes  uint64        `json:"reused_bytes"`
	Code         string        `json:"code"`
	PlanID       string        `json:"plan_id"`
	PlanDigest   string        `json:"plan_digest"`
	Version      string        `json:"version"`
	Target       string        `json:"target"`
	Categories   any           `json:"categories"`
	SpaceByFS    any           `json:"space_by_fs"`
	State        string        `json:"state"`
	ErrorCode    string        `json:"error_code"`
	RetryAction  string        `json:"retry_action"`
}

// MarshalJSON keeps Rust's non-optional Vec<Game> readable in completion
// receipts even when an event has no game list.
func (e Event) MarshalJSON() ([]byte, error) {
	type event Event
	if e.Games == nil {
		e.Games = []Game{}
	}
	return json.Marshal(event(e))
}

func boolean(v bool) *bool { return &v }
func result(message string) Event {
	return Event{Kind: "result", OK: boolean(true), UserMessage: message}
}

type Chunk struct {
	Name           string `json:"name"`
	MD5            string `json:"md5"`
	Offset         uint64 `json:"offset"`
	Size           uint64 `json:"size"`
	CompressedSize uint64 `json:"compressed_size"`
	URL            string `json:"url"`
	Compressed     bool   `json:"compressed"`
}
type Asset struct {
	Name      string  `json:"name"`
	MD5       string  `json:"md5"`
	Size      uint64  `json:"size"`
	Directory bool    `json:"directory"`
	Category  string  `json:"category"`
	Chunks    []Chunk `json:"chunks"`
}
type Content struct {
	Code           string   `json:"code"`
	Version        string   `json:"version"`
	Branch         string   `json:"branch"`
	BuildID        string   `json:"build_id"`
	Assets         []Asset  `json:"assets"`
	Categories     []string `json:"categories"`
	PreviousAssets []Asset  `json:"previous_assets"`
}
