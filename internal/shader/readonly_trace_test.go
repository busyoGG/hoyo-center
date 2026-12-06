package shader

import "testing"

func TestReadOnlyTraceRequiresSuccessfulOpen(t *testing.T) {
	for _, tc := range []struct {
		name, trace string
		want        bool
	}{
		{"success", `10 openat(AT_FDCWD, "/cache/hoyo_pairs.foz", O_RDONLY|O_CLOEXEC) = 3`, true},
		{"external", `10 openat(AT_FDCWD, "/outside/hoyo_pairs.foz", O_RDONLY) = 3`, false},
		{"prefix-trick", `10 openat(AT_FDCWD, "/cache-other/hoyo_pairs.foz", O_RDONLY) = 3`, false},
		{"traversal", `10 openat(AT_FDCWD, "/cache/../outside/hoyo_pairs.foz", O_RDONLY) = 3`, false},
		{"relative", `10 openat(AT_FDCWD, "hoyo_pairs.foz", O_RDONLY) = 3`, false},
		{"nested", `10 openat(AT_FDCWD, "/cache/mesa_shader_cache_sf/driver/RADV/hoyo_pairs.foz", O_RDONLY) = 3`, true},
		{"missing", `10 openat(AT_FDCWD, "/cache/hoyo_pairs.foz", O_RDONLY) = -1 ENOENT`, false},
		{"writable", `10 openat(AT_FDCWD, "/cache/hoyo_pairs.foz", O_RDWR) = 3`, false},
		{"index-only", `10 openat(AT_FDCWD, "/cache/hoyo_pairs_idx.foz", O_RDONLY) = 3`, false},
		{"unfinished", `10 openat(AT_FDCWD, "/cache/hoyo_pairs.foz", O_RDONLY <unfinished ...>`, false},
		{"resumed", `10 openat(AT_FDCWD, "/cache/hoyo_pairs.foz", O_RDONLY <unfinished ...>` + "\n" + `10 <... openat resumed>) = 4`, true},
		{"resumed-failed", `10 openat(AT_FDCWD, "/cache/hoyo_pairs.foz", O_RDONLY <unfinished ...>` + "\n" + `10 <... openat resumed>) = -1 ENOENT`, false},
		{"different-pid", `10 openat(AT_FDCWD, "/cache/hoyo_pairs.foz", O_RDONLY <unfinished ...>` + "\n" + `11 <... openat resumed>) = 4`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := confirmedReadOnlyLibraryOpen([]byte(tc.trace), "/cache"); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}
