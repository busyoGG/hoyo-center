package main

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// First-install protocol v1 (Python owns canonical plan_digest and publication).
// Commands: install plan|fetch|verify --json; exactly one JSON stdin object and
// one JSONL terminal. Unknown fields in plan are intentionally tolerated.
// install_content carries content directly (no nested plan/content wrapper).
// Assets: {path,size,md5,chunks:[{url,md5,size,compressed_size,offset,encoding}]}.
// Chunk md5 covers decoded bytes; encoding is raw or zstd; offset is in file.
// Generated artifacts: {path,recipe_id,recipe_version,inputs,content,size,sha256}.
// Receipts echo plan_digest, inventory_oracle_version=1, inventory_digest,
// file_count, verified_bytes; install_verified additionally has verified:true.
// No terminal success is emitted unless the operation actually completes.
type installChunk struct {
	URL            string `json:"url"`
	MD5            string `json:"md5"`
	Size           int64  `json:"size"`
	CompressedSize int64  `json:"compressed_size"`
	Offset         int64  `json:"offset"`
	Encoding       string `json:"encoding"`
}
type installAsset struct {
	Path   string         `json:"path"`
	Size   int64          `json:"size"`
	MD5    string         `json:"md5"`
	Chunks []installChunk `json:"chunks"`
}
type installGenerated struct {
	Path          string            `json:"path"`
	RecipeID      string            `json:"recipe_id"`
	RecipeVersion int               `json:"recipe_version"`
	Inputs        map[string]string `json:"inputs"`
	Content       string            `json:"content"`
	Size          int64             `json:"size"`
	SHA256        string            `json:"sha256"`
}
type installContent struct {
	SchemaVersion          int                `json:"schema_version"`
	Code                   string             `json:"code"`
	OfficialGameID         string             `json:"official_game_id"`
	Region                 string             `json:"region"`
	Branch                 string             `json:"branch"`
	Version                string             `json:"version"`
	PackageID              string             `json:"package_id"`
	BuildID                string             `json:"build_id"`
	Categories             []installCategory  `json:"categories"`
	Assets                 []installAsset     `json:"assets"`
	GeneratedArtifacts     []installGenerated `json:"generated_artifacts"`
	SupportContract        installSupport     `json:"support_contract"`
	InventoryOracleVersion int                `json:"inventory_oracle_version"`
	NetworkBytes           int64              `json:"network_bytes"`
	InstalledBytes         int64              `json:"installed_bytes"`
	CacheBytes             int64              `json:"cache_bytes"`
	PeakBytes              int64              `json:"peak_bytes"`
}
type installCategory struct {
	ID               string `json:"category_id"`
	MatchingField    string `json:"matching_field"`
	ManifestID       string `json:"id"`
	Checksum         string `json:"checksum"`
	URL              string `json:"url"`
	CompressedSize   int64  `json:"compressed_size"`
	UncompressedSize int64  `json:"uncompressed_size"`
}
type installSupport struct {
	ID            string   `json:"id"`
	Status        string   `json:"status"`
	Sources       []string `json:"sources"`
	RuntimeRecipe string   `json:"runtime_recipe"`
}
type installRequest struct {
	SchemaVersion  int            `json:"schema_version"`
	Code           string         `json:"code"`
	OfficialGameID string         `json:"official_game_id"`
	Region         string         `json:"region"`
	Branch         string         `json:"branch"`
	Version        string         `json:"version"`
	Plan           installContent `json:"plan"`
	PlanDigest     string         `json:"plan_digest"`
	PayloadRoot    string         `json:"payload_root"`
	ScratchRoot    string         `json:"scratch_root"`
	SpoolRoot      string         `json:"spool_root"`
}

const installRecipe = "hk4e-cn-complete-7.2-v1"
const installRuntimeSource = "https://github.com/an-anime-team/anime-game-core/blob/6f9ffac1f9e302043de323dc573537d5f992d43c/src/games/genshin/version_diff.rs#L279-L328"

func installDigest(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func installMD5(b []byte) string    { s := md5.Sum(b); return hex.EncodeToString(s[:]) }
func installHex(s string, n int) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == n && s == strings.ToLower(s)
}
func installPath(p string) bool {
	return p != "" && p != "." && path.Clean(p) == p && !strings.HasPrefix(p, "/") && !strings.ContainsAny(p, "\\:\x00\r\n") && p != ".." && !strings.HasPrefix(p, "../")
}
func installURL(s string) bool {
	u, e := url.Parse(s)
	if e != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	// HTTP is deliberately restricted to local fixture servers, never production CDNs.
	return u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1" || u.Hostname() == "localhost")
}
func installRead(ctx context.Context, c *http.Client, u string, max int64) ([]byte, error) {
	if !installURL(u) || max < 0 || max > 64<<20 {
		return nil, errors.New("invalid metadata URL or size")
	}
	req, e := http.NewRequestWithContext(ctx, "GET", u, nil)
	if e != nil {
		return nil, e
	}
	r, e := c.Do(req)
	if e != nil {
		return nil, e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP status %d", r.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, max+1))
	if e == nil && int64(len(b)) > max {
		e = errors.New("metadata exceeds bound")
	}
	return b, e
}
func installJSON(ctx context.Context, c *http.Client, u string, v any) error {
	b, e := installRead(ctx, c, u, 4<<20)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}
func installClient() *http.Client {
	return &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || !installURL(r.URL.String()) {
			return errors.New("unsafe redirect")
		}
		return nil
	}}
}
func installEndpoint(r installRequest) (endpoint, error) {
	if r.SchemaVersion != 1 || r.Branch != "main" {
		return endpoint{}, errors.New("schema_version=1 and branch=main required")
	}
	switch r.Region {
	case "cn", "CNREL":
		return endpoints[0], nil
	case "global", "OSREL":
		return endpoints[1], nil
	}
	return endpoint{}, errors.New("explicit cn/CNREL or global/OSREL region required")
}
func installResolve(ctx context.Context, c *http.Client, r installRequest) (installContent, error) {
	ep, e := installEndpoint(r)
	if e != nil {
		return installContent{}, e
	}
	gid := gameMap[code(ep)][r.Code]
	if gid == "" {
		return installContent{}, errors.New("unsupported_complete_content: no official configured-region identity")
	}
	if r.OfficialGameID != "" && r.OfficialGameID != gid {
		return installContent{}, errors.New("official game identity mismatch")
	}
	profile, supported := installProfileFor(r.Code, "cn")
	if !supported || ep.Region != regionCNREL {
		return installContent{}, fmt.Errorf("unsupported_complete_content: %s/%s full-install profile not configured", r.Code, ep.Name)
	}
	var br branchesRoot
	s := newSophonURL(ep.Region, gid, branchMain, ep.Launcher, ep.PlatApp)
	branchURL := ep.API + "/hyp/hyp-connect/api/getGameBranches?launcher_id=" + url.QueryEscape(ep.Launcher) + "&game_ids%5B%5D=" + url.QueryEscape(gid)
	if e = installJSON(ctx, c, branchURL, &br); e != nil {
		return installContent{}, e
	}
	if br.Retcode != 0 || len(br.Data.GameBranches) != 1 || br.Data.GameBranches[0].Game.ID != gid || br.Data.GameBranches[0].Game.Biz != r.Code+"_cn" {
		return installContent{}, errors.New("branch official identity mismatch")
	}
	b := br.Data.GameBranches[0].Main
	if b.Branch != "main" || b.PackageID == "" || b.Tag == "" || r.Version != "" && b.Tag != r.Version {
		return installContent{}, errors.New("released branch/tag mismatch")
	}
	// This recipe is supported only for the metadata-evidenced released build.
	if b.Tag != profile.version || b.PackageID != profile.packageID {
		return installContent{}, errors.New("unsupported_complete_content: released version outside evidenced runtime contract")
	}
	s.packageID = b.PackageID
	s.password = b.Password
	bu, _ := url.Parse(s.sophonBase)
	q := bu.Query()
	q.Set("branch", "main")
	q.Set("tag", b.Tag)
	q.Set("package_id", b.PackageID)
	q.Set("password", b.Password)
	q.Set("plat_app", s.platApp)
	bu.RawQuery = q.Encode()
	var build buildBranch
	if e = installJSON(ctx, c, bu.String(), &build); e != nil {
		return installContent{}, e
	}
	if build.Retcode != 0 || build.Data.Tag != b.Tag || build.Data.BuildID != profile.buildID {
		return installContent{}, errors.New("build/tag mismatch or unevidenced runtime build")
	}
	sources := append([]string{branchURL, strings.Split(bu.String(), "?")[0] + "?branch=main&tag=" + b.Tag + "&package_id=" + b.PackageID}, profile.sources...)
	sources = append(sources, "update.py:installed_version (registration-only descriptor; not runtime completeness evidence)")
	return installResolveBuild(ctx, c, r, gid, b, build.Data, sources)
}

func installResolveBuild(ctx context.Context, c *http.Client, r installRequest, gid string, b branchesMain, build buildData, sources []string) (installContent, error) {
	profile, supported := installProfileFor(r.Code, r.Region)
	if !supported || b.Branch != "main" || b.Tag != profile.version || b.PackageID != profile.packageID || build.Tag != b.Tag || build.BuildID != profile.buildID || gid != gameMap["CNREL"][r.Code] {
		return installContent{}, errors.New("unsupported_complete_content: released identity/profile mismatch")
	}
	out := installContent{SchemaVersion: 1, Code: r.Code, OfficialGameID: gid, Region: "cn", Branch: "main", Version: b.Tag, PackageID: b.PackageID, BuildID: build.BuildID, InventoryOracleVersion: 1, Categories: []installCategory{}, Assets: []installAsset{}, GeneratedArtifacts: []installGenerated{}, SupportContract: installSupport{profile.recipe, "supported", sources, profile.recipe}}
	expected := map[string]string{}
	for _, cat := range b.Categories {
		if _, ok := expected[cat.MatchingField]; ok {
			return out, errors.New("duplicate category")
		}
		expected[cat.MatchingField] = cat.CategoryID
	}
	for _, name := range []string{"game", "zh-cn", "en-us", "ja-jp", "ko-kr"} {
		if expected[name] == "" {
			return out, errors.New("missing required game/audio category")
		}
	}
	if len(expected) != 5 || len(build.Manifests) != 5 {
		return out, errors.New("unknown or missing released categories")
	}
	seenCats := map[string]bool{}
	assets := map[string]installAsset{}
	for _, m := range build.Manifests {
		id := fmt.Sprint(int64(m.CategoryID))
		if expected[m.MatchingField] != id || seenCats[id] || bool(m.ManifestDownload.Encryption) || bool(m.ChunkDownload.Encryption) || m.ManifestDownload.Password != "" || m.ChunkDownload.Password != "" {
			return out, errors.New("category mismatch/encryption unsupported")
		}
		seenCats[id] = true
		if !installHex(m.Manifest.Checksum, 16) || m.Manifest.ID == "" || strings.ContainsAny(m.Manifest.ID, "/\\?") {
			return out, errors.New("invalid manifest identity/checksum")
		}
		u := strings.TrimRight(m.ManifestDownload.URLPrefix, "/") + "/" + m.Manifest.ID + m.ManifestDownload.URLSuffix
		compressed, e := installRead(ctx, c, u, int64(m.Manifest.CompressedSize))
		if e != nil {
			return out, e
		}
		if int64(len(compressed)) != int64(m.Manifest.CompressedSize) {
			return out, errors.New("manifest compressed size mismatch")
		}
		data := compressed
		if bool(m.ManifestDownload.Compression) {
			data, e = installDecode(compressed, int64(m.Manifest.UncompressedSize))
			if e != nil {
				return out, e
			}
		}
		if int64(len(data)) != int64(m.Manifest.UncompressedSize) || installMD5(data) != m.Manifest.Checksum {
			return out, errors.New("manifest checksum/size mismatch")
		}
		out.Categories = append(out.Categories, installCategory{id, m.MatchingField, m.Manifest.ID, m.Manifest.Checksum, u, int64(m.Manifest.CompressedSize), int64(m.Manifest.UncompressedSize)})
		proto, e := parseManifestProto(data)
		if e != nil {
			return out, e
		}
		for _, p := range proto {
			if p.Type != 0 {
				return out, errors.New("unknown manifest asset type")
			}
			a := installAsset{Path: p.Name, Size: p.Size, MD5: p.Hash, Chunks: []installChunk{}}
			for _, ch := range p.Chunks {
				enc := "raw"
				if bool(m.ChunkDownload.Compression) {
					enc = "zstd"
				}
				if ch.Name == "" || strings.ContainsAny(ch.Name, "/\\?") {
					return out, errors.New("invalid chunk identity")
				}
				a.Chunks = append(a.Chunks, installChunk{strings.TrimRight(m.ChunkDownload.URLPrefix, "/") + "/" + ch.Name + m.ChunkDownload.URLSuffix, ch.HashDecompressed, ch.SizeDecompressed, ch.Size, ch.Offset, enc})
			}
			if prev, ok := assets[a.Path]; ok {
				if prev.Size != a.Size || prev.MD5 != a.MD5 {
					return out, errors.New("conflicting duplicate asset")
				}
				continue
			}
			assets[a.Path] = a
		}
	}
	// Deploy only official inventory and our registration descriptor; never
	// guess audio records or claim first-run hot updates are already installed.
	for _, required := range profile.required {
		if _, ok := assets[required]; !ok {
			return out, fmt.Errorf("missing evidenced runtime asset %s", required)
		}
	}
	for _, a := range assets {
		out.Assets = append(out.Assets, a)
	}
	sort.Slice(out.Assets, func(i, j int) bool { return out.Assets[i].Path < out.Assets[j].Path })
	if _, ok := assets["config.ini"]; ok {
		return out, errors.New("unsupported_complete_content: official config.ini conflicts with descriptor recipe")
	}
	out.GeneratedArtifacts = append(out.GeneratedArtifacts, installDescriptor(out))
	installTotals(&out)
	if e := installValidate(out); e != nil {
		return out, e
	}
	return out, nil
}
func installDescriptor(p installContent) installGenerated {
	content := "[General]\ngame_version=" + p.Version + "\n"
	return installGenerated{"config.ini", installRecipeFor(p), 1, map[string]string{"code": p.Code, "official_game_id": p.OfficialGameID, "region": p.Region, "version": p.Version, "package_id": p.PackageID, "build_id": p.BuildID}, content, int64(len(content)), installDigest([]byte(content))}
}
func installTotals(p *installContent) {
	p.NetworkBytes = 0
	p.InstalledBytes = 0
	seen := map[string]bool{}
	for _, a := range p.Assets {
		p.InstalledBytes += a.Size
		for _, ch := range a.Chunks {
			k := ch.URL + ":" + ch.MD5
			if !seen[k] {
				p.NetworkBytes += ch.CompressedSize
				seen[k] = true
			}
		}
	}
	for _, g := range p.GeneratedArtifacts {
		p.InstalledBytes += g.Size
	}
	p.CacheBytes = p.NetworkBytes
	p.PeakBytes = p.InstalledBytes + p.CacheBytes + 128<<20
}
func installDecode(b []byte, n int64) ([]byte, error) {
	if n < 0 || n > 64<<20 {
		return nil, errors.New("decoded metadata/chunk exceeds bound")
	}
	rd, e := zstdStreamReader(strings.NewReader(string(b)))
	if e != nil {
		return nil, e
	}
	defer rd.Close()
	d, e := io.ReadAll(io.LimitReader(rd, n+1))
	if e == nil && int64(len(d)) != n {
		e = errors.New("decoded size mismatch")
	}
	return d, e
}

func installValidate(p installContent) error {
	profile, supported := installProfileFor(p.Code, p.Region)
	if !supported || p.SchemaVersion != 1 || p.InventoryOracleVersion != 1 || p.Branch != "main" || p.OfficialGameID != gameMap["CNREL"][p.Code] || p.Version != profile.version || p.PackageID != profile.packageID || p.BuildID != profile.buildID {
		return errors.New("unsupported_complete_content: identity/recipe/oracle mismatch")
	}
	if p.SupportContract.ID != profile.recipe || p.SupportContract.RuntimeRecipe != profile.recipe || p.SupportContract.Status != "supported" || len(p.SupportContract.Sources) == 0 {
		return errors.New("missing support evidence")
	}
	if len(p.Assets) == 0 || len(p.Categories) != 5 {
		return errors.New("incomplete official inventory/categories")
	}
	cats := map[string]bool{}
	for _, c := range p.Categories {
		if cats[c.MatchingField] || !installHex(c.Checksum, 16) {
			return errors.New("invalid category")
		}
		cats[c.MatchingField] = true
	}
	for _, c := range []string{"game", "zh-cn", "en-us", "ja-jp", "ko-kr"} {
		if !cats[c] {
			return errors.New("missing audio/game category")
		}
	}
	paths := map[string]bool{}
	chunkIDs := map[string]installChunk{}
	for _, a := range p.Assets {
		if !installPath(a.Path) || paths[a.Path] || a.Size < 0 || !installHex(a.MD5, 16) {
			return fmt.Errorf("invalid asset %q", a.Path)
		}
		paths[a.Path] = true
		pos := int64(0)
		for _, ch := range a.Chunks {
			if ch.Offset != pos || ch.Size <= 0 || ch.Size > 64<<20 || ch.CompressedSize <= 0 || ch.CompressedSize > 64<<20 || !installHex(ch.MD5, 16) || !installURL(ch.URL) || (ch.Encoding != "raw" && ch.Encoding != "zstd") || ch.Encoding == "raw" && ch.Size != ch.CompressedSize {
				return fmt.Errorf("invalid chunk for %s", a.Path)
			}
			if pos > a.Size-ch.Size {
				return errors.New("chunk exceeds file size")
			}
			pos += ch.Size
			if prev, ok := chunkIDs[ch.URL]; ok && (prev.MD5 != ch.MD5 || prev.Size != ch.Size || prev.CompressedSize != ch.CompressedSize || prev.Encoding != ch.Encoding) {
				return errors.New("conflicting chunk identity")
			}
			chunkIDs[ch.URL] = ch
		}
		if pos != a.Size {
			return errors.New("incomplete file chunks")
		}
	}
	if p.Code == "hyg" {
		for _, required := range profile.required {
			if !paths[required] {
				return fmt.Errorf("missing required official runtime file %s", required)
			}
		}
	}
	if len(p.GeneratedArtifacts) != 1 {
		return errors.New("generated whitelist must contain exact descriptor")
	}
	g := p.GeneratedArtifacts[0]
	want := installDescriptor(p)
	x, _ := json.Marshal(g)
	y, _ := json.Marshal(want)
	if string(x) != string(y) || paths[g.Path] {
		return errors.New("generated descriptor recipe/inputs/content/hash conflict")
	}
	paths[g.Path] = true
	for name := range paths {
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if paths[parent] {
				return errors.New("file-directory collision")
			}
		}
	}
	return nil
}

// Every filesystem operation is confined to os.Root. Roots must already exist,
// every component must be a real directory, and regular files have no links.
func installRoot(p string) (*os.Root, error) {
	if !filepath.IsAbs(p) || filepath.Clean(p) != p {
		return nil, errors.New("absolute clean root required")
	}
	cur := string(filepath.Separator)
	for _, part := range strings.Split(strings.TrimPrefix(p, cur), string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		st, e := os.Lstat(cur)
		if e != nil {
			return nil, e
		}
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("unsafe root component")
		}
	}
	return os.OpenRoot(p)
}
func installParents(root *os.Root, p string, create bool) error {
	dir := path.Dir(p)
	if dir == "." {
		return nil
	}
	cur := ""
	for _, part := range strings.Split(dir, "/") {
		cur = path.Join(cur, part)
		st, e := root.Lstat(cur)
		if os.IsNotExist(e) && create {
			if e = root.Mkdir(cur, 0700); e != nil && !os.IsExist(e) {
				return e
			}
			st, e = root.Lstat(cur)
		}
		if e != nil {
			return e
		}
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return errors.New("unsafe directory component")
		}
	}
	return nil
}
func installOpen(root *os.Root, p string, flag int) (*os.File, error) {
	if !installPath(p) {
		return nil, errors.New("unsafe path")
	}
	if e := installParents(root, p, false); e != nil {
		return nil, e
	}
	// O_NOFOLLOW prevents even confined symlink leaves from being dereferenced.
	f, e := root.OpenFile(p, flag|installNoFollow, 0600)
	if e != nil {
		return nil, e
	}
	s, e := f.Stat()
	if e != nil || !s.Mode().IsRegular() || installLinked(s) {
		f.Close()
		return nil, errors.New("not an unlinked regular file")
	}
	return f, nil
}
func installCheckFile(root *os.Root, p string, n int64, hash string, sha bool) error {
	f, e := installOpen(root, p, os.O_RDONLY)
	if e != nil {
		return e
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil {
		return e
	}
	if s.Size() != n {
		return fmt.Errorf("size mismatch: %s", p)
	}
	h := md5.New()
	if sha {
		h = sha256.New()
	}
	size, e := io.Copy(h, f)
	if e != nil {
		return e
	}
	if size != n || hex.EncodeToString(h.Sum(nil)) != hash {
		return fmt.Errorf("hash mismatch: %s", p)
	}
	return nil
}
func installWrite(root *os.Root, p string, write func(*os.File) error) error {
	if e := installParents(root, p, true); e != nil {
		return e
	}
	// Files are built in private scratch, never truncate a final payload entry.
	f, e := installOpen(root, p, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if e != nil {
		return e
	}
	e = write(f)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		_ = root.Remove(p)
	}
	return e
}

type installReceipt struct {
	Type                   string `json:"type"`
	PlanDigest             string `json:"plan_digest"`
	InventoryOracleVersion int    `json:"inventory_oracle_version"`
	InventoryDigest        string `json:"inventory_digest"`
	FileCount              int    `json:"file_count"`
	VerifiedBytes          int64  `json:"verified_bytes"`
	Verified               bool   `json:"verified"`
}

func installVerify(p installContent, digest string, root *os.Root) (installReceipt, error) {
	r := installReceipt{Type: "install_verified", PlanDigest: digest, InventoryOracleVersion: 1}
	if e := installValidate(p); e != nil {
		return r, e
	}
	allowed := map[string]bool{}
	dirs := map[string]bool{".": true}
	lines := []string{}
	for _, a := range p.Assets {
		if e := installCheckFile(root, a.Path, a.Size, a.MD5, false); e != nil {
			return r, e
		}
		allowed[a.Path] = true
		r.FileCount++
		r.VerifiedBytes += a.Size
		lines = append(lines, fmt.Sprintf("official\x00%s\x00%d\x00%s\n", a.Path, a.Size, a.MD5))
	}
	for _, g := range p.GeneratedArtifacts {
		if e := installCheckFile(root, g.Path, g.Size, g.SHA256, true); e != nil {
			return r, e
		}
		allowed[g.Path] = true
		r.FileCount++
		r.VerifiedBytes += g.Size
		lines = append(lines, fmt.Sprintf("generated\x00%s\x00%d\x00%s\n", g.Path, g.Size, g.SHA256))
	}
	for p := range allowed {
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			dirs[d] = true
		}
	}
	var walk func(string) error
	walk = func(dir string) error {
		f, e := root.Open(dir)
		if e != nil {
			return e
		}
		entries, e := f.ReadDir(-1)
		f.Close()
		if e != nil {
			return e
		}
		for _, entry := range entries {
			p := path.Join(dir, entry.Name())
			st, e := root.Lstat(p)
			if e != nil {
				return e
			}
			if st.Mode()&os.ModeSymlink != 0 {
				return errors.New("symlink in inventory")
			}
			if st.IsDir() {
				if !dirs[p] {
					return fmt.Errorf("extra directory: %s", p)
				}
				if e = walk(p); e != nil {
					return e
				}
			} else if !st.Mode().IsRegular() || !allowed[p] {
				return fmt.Errorf("extra/special file: %s", p)
			}
		}
		return nil
	}
	if e := walk("."); e != nil {
		return r, e
	}
	sort.Strings(lines)
	r.InventoryDigest = installDigest([]byte("inventory-v1\n" + strings.Join(lines, "")))
	r.Verified = true
	return r, nil
}

func installFetch(ctx context.Context, c *http.Client, p installContent, digest string, payload, scratch, spool *os.Root) (installReceipt, error) {
	if e := installValidate(p); e != nil {
		return installReceipt{}, e
	}
	ctx, closeCache := withInstallSourceCache(ctx)
	defer closeCache()
	for _, a := range p.Assets {
		if installCheckFile(payload, a.Path, a.Size, a.MD5, false) == nil {
			continue
		}
		// A corrupt owned staged regular file can be replaced, but not a link or
		// special entry, and never anything in a published tree (verify-only).
		if st, e := payload.Lstat(a.Path); e == nil {
			if !st.Mode().IsRegular() || installLinked(st) {
				return installReceipt{}, errors.New("unsafe staged file")
			}
			if e = payload.Remove(a.Path); e != nil {
				return installReceipt{}, e
			}
		} else if !os.IsNotExist(e) {
			return installReceipt{}, e
		}
		temp := installDigest([]byte(a.Path)) + ".asset"
		if st, e := scratch.Lstat(temp); e == nil {
			if !st.Mode().IsRegular() || installLinked(st) {
				return installReceipt{}, errors.New("unsafe scratch entry")
			}
			if e = scratch.Remove(temp); e != nil {
				return installReceipt{}, e
			}
		}
		e := installWrite(scratch, temp, func(out *os.File) error {
			for _, ch := range a.Chunks {
				if reused, err := installCopyCachedChunk(ctx, ch, out); err != nil {
					return err
				} else if reused {
					continue
				}
				name, e := installCachedChunk(ctx, c, spool, ch)
				if e != nil {
					return e
				}
				f, e := installOpen(spool, name, os.O_RDONLY)
				if e != nil {
					return e
				}
				var reader io.Reader = f
				var dec io.ReadCloser
				if ch.Encoding == "zstd" {
					dec, e = zstdStreamReader(f)
					if e != nil {
						f.Close()
						return e
					}
					reader = dec
				}
				h := md5.New()
				n, e := io.Copy(io.MultiWriter(out, h), io.LimitReader(reader, ch.Size+1))
				if dec != nil {
					dec.Close()
				}
				f.Close()
				if e != nil {
					return e
				}
				if n != ch.Size || hex.EncodeToString(h.Sum(nil)) != ch.MD5 {
					_ = spool.Remove(name)
					return errors.New("chunk integrity mismatch")
				}
			}
			return nil
		})
		if e != nil {
			return installReceipt{}, e
		}
		if e = installCheckFile(scratch, temp, a.Size, a.MD5, false); e != nil {
			return installReceipt{}, e
		}
		// Copy through rooted files so split scratch/payload filesystems are safe.
		e = installWrite(payload, a.Path, func(dst *os.File) error {
			src, e := installOpen(scratch, temp, os.O_RDONLY)
			if e != nil {
				return e
			}
			defer src.Close()
			_, e = io.Copy(dst, src)
			return e
		})
		if e != nil {
			return installReceipt{}, e
		}
		if e = scratch.Remove(temp); e != nil {
			return installReceipt{}, e
		}
	}
	for _, g := range p.GeneratedArtifacts {
		if installCheckFile(payload, g.Path, g.Size, g.SHA256, true) == nil {
			continue
		}
		// Never overwrite generated metadata on retry: drift requires explicit
		// diagnosis, not an automatic metadata repair exemption.
		if _, e := payload.Lstat(g.Path); !os.IsNotExist(e) {
			return installReceipt{}, errors.New("generated metadata conflict")
		}
		if e := installWrite(payload, g.Path, func(f *os.File) error { _, e := io.WriteString(f, g.Content); return e }); e != nil {
			return installReceipt{}, e
		}
	}
	r, e := installVerify(p, digest, payload)
	r.Type = "install_fetched"
	return r, e
}

func installCachedChunk(ctx context.Context, c *http.Client, spool *os.Root, ch installChunk) (string, error) {
	name := installDigest([]byte(ch.URL+":"+ch.MD5)) + ".chunk"
	partial := name + ".partial"
	// Reused compressed cache must decode and hash before any bytes are trusted.
	valid := func(p string) bool {
		f, e := installOpen(spool, p, os.O_RDONLY)
		if e != nil {
			return false
		}
		defer f.Close()
		s, e := f.Stat()
		if e != nil || s.Size() != ch.CompressedSize {
			return false
		}
		var rd io.Reader = f
		var dec io.ReadCloser
		if ch.Encoding == "zstd" {
			dec, e = zstdStreamReader(f)
			if e != nil {
				return false
			}
			defer dec.Close()
			rd = dec
		}
		h := md5.New()
		n, e := io.Copy(h, io.LimitReader(rd, ch.Size+1))
		return e == nil && n == ch.Size && hex.EncodeToString(h.Sum(nil)) == ch.MD5
	}
	if valid(name) {
		return name, nil
	}
	if st, e := spool.Lstat(name); e == nil {
		if !st.Mode().IsRegular() || installLinked(st) {
			return "", errors.New("unsafe cache entry")
		}
		if e = spool.Remove(name); e != nil {
			return "", e
		}
	}
	offset := int64(0)
	if st, e := spool.Lstat(partial); e == nil {
		if !st.Mode().IsRegular() || installLinked(st) {
			return "", errors.New("unsafe partial entry")
		}
		offset = st.Size()
		if offset > ch.CompressedSize {
			if e = spool.Remove(partial); e != nil {
				return "", e
			}
			offset = 0
		}
	} else if !os.IsNotExist(e) {
		return "", e
	}
	if offset == ch.CompressedSize {
		if valid(partial) {
			if e := spool.Rename(partial, name); e != nil {
				return "", e
			}
			return name, nil
		}
		if e := spool.Remove(partial); e != nil {
			return "", e
		}
		offset = 0
	}
	req, e := http.NewRequestWithContext(ctx, "GET", ch.URL, nil)
	if e != nil {
		return "", e
	}
	req.Header.Set("Accept-Encoding", "identity")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	res, e := c.Do(req)
	if e != nil {
		return "", e
	}
	defer res.Body.Close()
	flag := os.O_CREATE | os.O_WRONLY
	if res.StatusCode == 200 {
		offset = 0
		flag |= os.O_TRUNC
	} else if res.StatusCode == 206 && offset > 0 {
		want := fmt.Sprintf("bytes %d-%d/%d", offset, ch.CompressedSize-1, ch.CompressedSize)
		if res.Header.Get("Content-Range") != want {
			return "", errors.New("invalid Content-Range")
		}
		flag |= os.O_APPEND
	} else {
		return "", fmt.Errorf("chunk HTTP status %d", res.StatusCode)
	}
	if res.ContentLength >= 0 && res.ContentLength != ch.CompressedSize-offset {
		return "", errors.New("chunk Content-Length mismatch")
	}
	f, e := installOpen(spool, partial, flag)
	if e != nil {
		return "", e
	}
	n, e := io.Copy(f, io.LimitReader(res.Body, ch.CompressedSize-offset+1))
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return "", e
	}
	if n != ch.CompressedSize-offset {
		return "", errors.New("incomplete chunk transfer (retained for retry)")
	}
	if !valid(partial) {
		_ = spool.Remove(partial)
		return "", errors.New("downloaded chunk integrity mismatch")
	}
	if e = spool.Rename(partial, name); e != nil {
		return "", e
	}
	return name, nil
}

func runInstall(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	emit := func(v any) error { return json.NewEncoder(out).Encode(v) }
	fail := func(e error, digest string) error {
		_ = emit(map[string]any{"type": "install_error", "error_code": "install_failed", "user_message": e.Error(), "plan_digest": digest})
		return e
	}
	if len(args) != 2 || args[1] != "--json" || (args[0] != "plan" && args[0] != "fetch" && args[0] != "verify") {
		return fail(errors.New("usage: install plan|fetch|verify --json"), "")
	}
	var r installRequest
	dec := json.NewDecoder(in)
	if e := dec.Decode(&r); e != nil {
		return fail(e, "")
	}
	var extra any
	if e := dec.Decode(&extra); e != io.EOF {
		return fail(errors.New("exactly one JSON request required"), r.PlanDigest)
	}
	if r.SchemaVersion != 1 {
		return fail(errors.New("schema_version=1 required"), r.PlanDigest)
	}
	if args[0] == "plan" {
		p, e := installResolve(ctx, installClient(), r)
		if e != nil {
			return fail(e, "")
		}
		b, _ := json.Marshal(p)
		var v map[string]any
		_ = json.Unmarshal(b, &v)
		v["type"] = "install_content"
		return emit(v)
	}
	if !installHex(r.PlanDigest, 32) {
		return fail(errors.New("plan_digest must be lowercase SHA256"), r.PlanDigest)
	}
	if e := installValidate(r.Plan); e != nil {
		return fail(e, r.PlanDigest)
	}
	payload, e := installRoot(r.PayloadRoot)
	if e != nil {
		return fail(e, r.PlanDigest)
	}
	defer payload.Close()
	var receipt installReceipt
	if args[0] == "verify" {
		receipt, e = installVerify(r.Plan, r.PlanDigest, payload)
	} else {
		if r.PayloadRoot == r.ScratchRoot || r.PayloadRoot == r.SpoolRoot || r.ScratchRoot == r.SpoolRoot || strings.HasPrefix(r.ScratchRoot, r.PayloadRoot+"/") || strings.HasPrefix(r.SpoolRoot, r.PayloadRoot+"/") {
			return fail(errors.New("roots must be disjoint"), r.PlanDigest)
		}
		scratch, se := installRoot(r.ScratchRoot)
		if se != nil {
			return fail(se, r.PlanDigest)
		}
		defer scratch.Close()
		spool, se := installRoot(r.SpoolRoot)
		if se != nil {
			return fail(se, r.PlanDigest)
		}
		defer spool.Close()
		receipt, e = installFetch(ctx, installClient(), r.Plan, r.PlanDigest, payload, scratch, spool)
	}
	if e != nil {
		return fail(e, r.PlanDigest)
	}
	return emit(receipt)
}
