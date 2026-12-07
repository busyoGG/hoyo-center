# Build dependencies

The application builds with Go/MyGo. The old Rust/GPUI workspace, manifests and
vendor tree have been removed. Normal go test ./... and go build now work without
a vendor-mode workaround; build scripts may keep -mod=mod explicitly.

Keep local MyGo sources, origin and licenses under third_party/mygo: the module
replacement is required for application rendering fixes. Updater fixture inputs
live under internal/updater/testdata/hyg-cn-1.0.0. Historical migration reports
may refer to the removed Rust implementation; those are not current build steps.
