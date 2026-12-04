# Go account backend / GUI migration contract

Package: `github.com/busyoGG/hoyo-center/internal/account`. Desktop-only Go/MyGo;
no Rust bridge, mobile backend, browser-cookie scraping, game launching, or
credential file fallback. All implementation changes are under `internal/account/`.

## Exact exported signatures

```go
func NewClient() *Client
func (*Client) CreateWebQR(ctx context.Context, expectedAccount string) (*QR, error)
func (*Client) PollWebQR(ctx context.Context, q *QR) (WebPoll, error)
func (*Client) CreateAppQR(ctx context.Context, consent bool, expectedAccount string) (*QR, error)
func (*Client) PollAppQR(ctx context.Context, q *QR) (AppPoll, error)
func (*Client) WebRoles(ctx context.Context, cred *Credential) ([]Role, error)
func (*Client) AppRoles(ctx context.Context, s *Session) ([]Role, error)
func (*Client) VerifyGenshinAccess(ctx context.Context, s *Session, r Role) (Access, error)
func (*Client) FetchZZZ(ctx context.Context, cred *Credential, r Role) (*Snapshot, error)
func (*Client) FetchStarRail(ctx context.Context, s *Session, r Role) (*Snapshot, error)
func (*Client) SyncZZZ(ctx context.Context, cred *Credential, r Role, store *SnapshotStore) (*Snapshot, error)
func (*Client) SyncStarRail(ctx context.Context, s *Session, r Role, store *SnapshotStore) (*Snapshot, error)

func (*QR) URL() string
func (*Credential) AccountID() string
func (*Session) AccountID() string
func (QR) String() string
func (QR) GoString() string
func (*QR) MarshalJSON() ([]byte, error)
func (Credential) String() string
func (Credential) GoString() string
func (*Credential) MarshalJSON() ([]byte, error)
func (Session) String() string
func (Session) GoString() string
func (*Session) MarshalJSON() ([]byte, error)
func (*APIError) Error() string

func NewVault() *Vault
func NewVaultWithStore(store SecretStore) *Vault
func (*Vault) Load() (web *Credential, app *Session, err error)
func (*Vault) SaveWeb(c *Credential) error
func (*Vault) SaveApp(s *Session) error
func (*Vault) ForgetWeb() error
func (*Vault) ForgetApp() error

type SecretStore interface {
    Get(service, account string) ([]byte, error)
    Set(service, account string, value []byte) error
    Delete(service, account string) error
}

func NewSnapshotStore(stateDir string) *SnapshotStore
func (*SnapshotStore) Load(aid, game string, r Role) (*Snapshot, error)
func (*SnapshotStore) MergeSave(next *Snapshot) (*Snapshot, error)
func (*Snapshot) Export() ([]byte, error)
func StarRailPools() []string
func ZZZPoolType(v any) (int, bool)
```

`Credential`, `Session`, `QR`, `Client`, `Vault`, `SnapshotStore` have no exported
fields. Credentials cannot be constructed or extracted by GUI code. Their JSON
serialization is `{}` and ordinary formatted diagnostics are redacted. `QR.URL()`
is solely for rendering the official QR; never log or export it. `APIError` exports
`Operation string`, `Code int`, `HTTPStatus int`; its operation names are local
constants, not remote text. `errors.Is` supports these sentinel errors:
`ErrConsent`, `ErrAccountMismatch`, `ErrRoleMismatch`, `ErrInvalidResponse`,
`ErrCredentials`, `ErrKeyring`, `ErrNotFound`, `ErrSnapshot`. Context cancellation
and deadline errors are returned without URL-bearing transport wrappers.

Data types:

```go
type Role struct {
    GameBiz string    // json: game_biz,omitempty
    GameUID string    // json: game_uid
    Region string     // json: region
    Nickname string   // json: nickname
    RegionName string // json: region_name
}
type QRStatus string
// Waiting="waiting", Scanned="scanned", Confirmed="confirmed",
// Expired="expired", Cancelled="cancelled"
type WebPoll struct { Status QRStatus; Credential *Credential }
type AppPoll struct { Status QRStatus; Session *Session }
type Access struct {
    Count int
    GameBiz string
    Pool int
    FullHistory bool // always false for the verification route
}
type Object map[string]any
type SnapshotKind string
// ZZZStatistics="zzz-statistics"
// StarRailStatistics="star-rail-statistics-five-star"
type Snapshot struct {
    Version int           // version (currently 1)
    AccountID string      // account_id,omitempty
    Game string           // game,omitempty: "zzz" or "star-rail"
    Kind SnapshotKind     // kind,omitempty
    Role Role             // role
    Updated int64         // updated, Unix seconds UTC
    Index Object          // index
    Brief Object          // brief,omitempty
    Pools []Object        // pools,omitempty (ZZZ)
    StarPools []StarPool  // star_pools,omitempty
}
type StarPool struct {
    Type string       // gacha_type
    Stat Object       // stat (cards from /pool_stat)
    FiveStar []Object // five_star, item-bearing official nodes only
    Progress []Object // progress, nodes without an item, NOT pulls
    Complete bool     // pagination_complete
}
```

Use `json.Number` or strings for official numeric fields; IDs are **never parsed
through float64**. `ZZZPoolType` accepts enum strings, decimal strings,
`json.Number`, int, int64, uint32 and uint64. `StarRailPools()` returns a fresh
slice, in order: `GachaType_AvatarUp`, `GachaType_EquipmentUp`,
`GachaType_CollabAvatarUp`, `GachaType_CollabEquipmentUp`, `GachaType_Newbie`,
`GachaType_Standard`.

## GUI flow and consent

1. Construct one `Client`, one `Vault`, one `SnapshotStore(stateDir)` for the app.
   Run network/keyring/disk work off the GUI thread. Client and store calls are
   goroutine-safe; keep one Vault/store per process to serialize changes.
2. `Vault.Load()` explicitly accesses the system keyring. Missing grants are nil.
   A keyring failure is an error, never permission to fall back to `games.json`.
   Inconsistent web/App account IDs return `ErrAccountMismatch` without restoring
   either grant. Let the user explicitly forget the unwanted grant.
3. Unified login remains the existing `ma-cn-passport/web` QR, useful for ZZZ.
   Pass the current App account ID as `expectedAccount` if one exists. A confirmed
   poll is valid only with an allow-listed Cookie Token and consistent account
   cookies. Then `SaveWeb`, and replace GUI state **only after save succeeds**.
4. App SToken authorization is a separate dialog disclosing broad account-level
   powers, not read-only pull access. Only after affirmative consent call
   `CreateAppQR(ctx, true, currentAccountID)`. It validates the official mobile
   URL and `token_types=1`. Poll uses the official App query endpoint, accepts
   only type-1 SToken with aid/mid, and checks the expected account. Then
   `SaveApp`; again replace GUI state only on successful keyring write.
5. Poll about every two seconds, respecting context cancellation. Waiting and
   Scanned are NOT successful login. Cancelled/Expired contain no new credential
   and do not change old credentials. Local cancellation means dropping the QR
   and cancelling its context; no revoke call is claimed. Ignore replies from
   obsolete/cancelled GUI jobs, including late confirmations.
6. `WebRoles` returns `nap_cn` roles. `AppRoles` returns only `hk4e_cn` and
   `hkrpg_cn`. Pass an actual returned Role unchanged to fetch/sync/verify.
   All data operations re-fetch roles and require exact business/UID/region
   ownership; they also reject inconsistent UIDs in responses.
7. Genshin: `VerifyGenshinAccess` requests `genAuthKey`, checks version/sign type,
   decodes percent escapes once without destroying literal Base64 '+', then reads
   limited-character pool 301 page 1, size 20, end_id=0. No credential cookies
   reach that endpoint. A zero count means only an empty returned first page.
   It is verification, not complete Genshin synchronization.
8. ZZZ: call `SyncZZZ` for complete official current/history statistics, including
   `has_data_vers` batches of four. The current totals replace older totals;
   historical pools and the maximum multiplicity of matching `cur_records` are
   retained. Never synthesize lower-rarity pulls from statistics.
9. Star Rail: call `SyncStarRail` with the existing explicitly consented Session;
   no additional QR or authkey is required. UI label: **“Warp statistics / five-star
   records”**, not “full pull history”.

## Verified Star Rail route implemented

- Existing SToken -> `passport-api.mihoyo.com/account/ma-cn-session/app/exchange`,
  type 1 -> 4, exact-body DS2 signature, current App/device headers.
- Exchanged web cookie ->
  `api-takumi.mihoyo.com/common/badge/v1/login/account`, selected CN role.
  A nonempty `e_hkrpg_token` Set-Cookie is mandatory; other event cookies are
  discarded. The original SToken is never sent to badge/statistics services.
- Official `act-api-takumi.mihoyo.com/event/rpg_gacha_record/index`, `/brief`,
  `/pool_stat`, `/five_star_list`, with game_biz, uid, region, badge_uid,
  badge_region and official Origin/Referer. All six pools are fetched.
- Five-star pages start at version_id=0/max_id=0, then use the exact server
  version_id/next_max_id until has_more=false; 300ms between continuation pages,
  context-aware. Repeated/missing cursors or >10,000 pages are errors, not silent
  truncation. No partial new snapshot is saved. Returned item nodes are deduped
  within their pool by uuid (or id); progress nodes remain separate.
- Old item history and pool cards survive later server history windows. Fresh
  totals/cards/records win on matching identities. Fresh progress replaces old
  progress so it cannot be mistaken for cumulative pulls. `Complete` means that
  this fetch exhausted pagination, **not** that the service retains all time.
- No GameToken is requested. Authkeys, exchanged Cookie Tokens and event tokens
  are request-local memory only, never exposed via public data APIs, keyring
  updates, snapshots, exports or diagnostics.

## System keyring and GPUI compatibility

`NewVault()` uses **MyGo secure storage** (`mygo.Secrets.Service(url)`, key
`mihoyo-cn`) for new writes. It requires the existing root MyGo dependency; no
additional direct dependency is introduced. SecretStore injection is for native
keyring alternatives/tests, **never a file store**.

The actual patched GPUI Linux source was inspected at
`vendor/gpui/src/platform/linux/platform.rs`: label **hoyo-center-account**,
attributes **url=<service URL>**, **username=mihoyo-cn**, raw JSON secret bytes.
This is not MyGo's service/account schema. On a missing MyGo entry only, Linux
compatibility reads invoke `secret-tool lookup url <URL> username mihoyo-cn`
without a shell or secret arguments. This matches GPUI attributes rather than
looking up `service=`. `secret-tool` must be installed for legacy discovery;
locked/unavailable keyrings and unavailable tools fail closed. No command runs
at package initialization. The compatibility adapter uses both exact attributes;
`secret-tool lookup` cannot additionally filter the GPUI label.

Service URLs and JSON inside the keyring remain:

- `WebKeyring = https://hoyo-center.local/accounts/mihoyo-cn`:
  `{"aid":"...","cookie":"..."}`.
- `AppKeyring = https://hoyo-center.local/accounts/gacha-cn`:
  `{"aid":"...","mid":"...","token":"...","device":"..."}`.
- `KeyringAccount = mihoyo-cn` for both.

Loading legacy data does not rewrite it. Saving stores only in MyGo; a present
new entry wins over legacy. Forget removes the matching legacy entry first and
then MyGo, avoiding resurrection. Each forget touches only its own grant; it
neither deletes statistics nor claims server-side revocation. Users revoke
remote clients in the official account security center. If switching accounts,
explicitly forget conflicting grants; do not silently overwrite one with another.

No actual keyring entries or account credentials were inspected or commands
against real keyrings executed during implementation/tests.

## Snapshot/export safety and compatibility

Pass the existing launch state directory to `NewSnapshotStore`. Paths:

```
<stateDir>/accounts/<aid>/zzz/<region>-<uid>.json
<stateDir>/accounts/<aid>/star-rail/<region>-<uid>.json
```

Rust ZZZ version-1 snapshots lacking account/game/kind/game_biz are recognized
only at the exact account-scoped ZZZ path. New snapshots bind account, game,
region and UID and refuse mismatched identities, malformed files or path
traversal. Fresh snapshots are merged with existing history in a per-store
critical section and atomically renamed from a same-directory 0600 temp file;
new directories are 0700. Errors omit local paths and raw file contents.

Only a recursive allow-list of known **statistics** fields is persisted/exported;
unknown response fields, credentials, diagnostics and authorization URLs are
not retained. URL strings with query/fragment/userinfo are discarded. Public
static HTTPS icon URLs may remain. Role/account identifiers are metadata, not
credentials. Unknown future official statistics fields will need an explicit
allow-list addition. Call `Snapshot.Export()` for safe GUI exports rather than
serializing arbitrary combined GUI state. No export-to-file function is supplied;
the GUI owns the user-selected destination. Files contain neither SToken nor
Cookie nor authkey. A corrupt old snapshot aborts saving rather than silently
losing history. This store assumes a trusted user-owned state directory and one
writer process; it is not an interprocess database or an anti-tamper boundary.

## Tests and root-module integration

All automated authorization traffic is to local `httptest` servers. Vault tests
use in-memory secret stores, including synthetic GPUI JSON; the production
keyring adapter is never called. Tests cover QR consent/status/account checks,
Cookie allow-list, role ownership, DS1/DS2, credential isolation, Genshin authkey
encoding/UID verification, ZZZ version batching/multiset history merge, Star Rail
six-pool pagination/large IDs/repeated cursors/badge-token requirement/partial
failure, sanitized errors, local store migration/isolation/permissions and safe
export. Race tests and vet are included in validation.

The root has a **Rust** `vendor/` directory, which triggers Go's automatic vendor
mode even though it has no Go vendor/modules.txt. The pre-existing root module
also lacks some MyGo transitive requirements/checksums. Under this task's strict
“only internal/account” ownership, neither root module files nor vendor were
changed. Validation uses a disposable external module copy:

```sh
cp go.mod /tmp/hoyo-account-test.mod
cp go.sum /tmp/hoyo-account-test.sum
GOFLAGS='-mod=mod -modfile=/tmp/hoyo-account-test.mod' go test ./internal/account
GOFLAGS='-mod=readonly -modfile=/tmp/hoyo-account-test.mod' go test -race -cover ./internal/account
GOFLAGS='-mod=readonly -modfile=/tmp/hoyo-account-test.mod' go vet ./internal/account
```

The root integrator must disable automatic Go vendoring (e.g. `GOFLAGS=-mod=mod`)
and allow Go to add the existing MyGo dependency's indirect requirements and sums.
The external validation copy resolved purego v0.11.1, go-qrcode
v0.0.0-20200617195104-da1b6568686e, x/text v0.43.0; no existing dependency was removed.

## Exact non-deliverables / limitations

- No GUI wiring outside this owned package; the above contract is ready for it.
- No full Genshin pull synchronization (only the requested genAuthKey access
  verification), full individual Star Rail 3/4/5-star pulls, game URL/cache import,
  overseas server support, or fix/claim for the previously rejected Star Rail
  authkey route. Official statistics/five-star sync is fully implemented instead.
- No actual authorized requests, actual-keyring integration test, game execution
  or live-account re-verification. Production routes follow the supplied verified
  research and are exercised with temporary stores/local HTTP only.
- GPUI legacy automatic discovery is Linux-only and needs secret-tool. MyGo new
  entries use its native desktop storage on supported operating systems. Existing
  GPUI macOS/Windows keychain layouts were not migrated or tested.
- No cross-process snapshot write lock; share one SnapshotStore in the desktop
  process. No encryption of non-secret statistics snapshots, no remote revocation.
- No root dependency/vendor edits due to ownership; see integration step above.
