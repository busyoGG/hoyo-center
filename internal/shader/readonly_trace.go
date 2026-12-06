package shader

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var traceOpen = regexp.MustCompile(`^([0-9]+) +openat\([^,]+, "([^"\n]+)", ([^\n]+?)\) += (-?[0-9]+)`)
var tracePending = regexp.MustCompile(`^([0-9]+) +openat\([^,]+, "([^"\n]+)", (.*?) <unfinished \.\.\.>`)
var traceResumed = regexp.MustCompile(`^([0-9]+) +<\.\.\. openat resumed>.*?\) += (-?[0-9]+)`)

// Require a successful read-only open, not merely an attempted library lookup.
func confirmedReadOnlyLibraryOpen(blob []byte, root string) bool {
	if !filepath.IsAbs(root) {
		return false
	}
	root = filepath.Clean(root)
	pending := map[string]bool{}
	library := func(path, flags string) bool {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return false
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return false
		}
		return filepath.Base(path) == "hoyo_pairs.foz" && strings.Contains(flags, "O_RDONLY") && !strings.Contains(flags, "O_RDWR") && !strings.Contains(flags, "O_WRONLY")
	}
	for _, line := range strings.Split(string(blob), "\n") {
		if m := traceOpen.FindStringSubmatch(line); m != nil {
			delete(pending, m[1])
			fd, err := strconv.ParseInt(m[4], 10, 64)
			if err == nil && fd >= 0 && library(m[2], m[3]) {
				return true
			}
			continue
		}
		if m := tracePending.FindStringSubmatch(line); m != nil {
			pending[m[1]] = library(m[2], m[3])
			continue
		}
		if m := traceResumed.FindStringSubmatch(line); m != nil {
			fd, err := strconv.ParseInt(m[2], 10, 64)
			valid := pending[m[1]]
			delete(pending, m[1])
			if valid && err == nil && fd >= 0 {
				return true
			}
		}
	}
	return false
}
