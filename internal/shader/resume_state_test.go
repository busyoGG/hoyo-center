package shader

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResumedTaskFinalState(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"failed", errors.New("verification miss"), "failed"},
		{"canceled", context.Canceled, "canceled"},
		{"success", nil, "ready"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			result := Result{State: "building", Directory: dir}
			if tc.err == nil {
				result.State = "ready"
			}
			if e := finishResumedTask(dir, &result, tc.err); e != nil {
				t.Fatal(e)
			}
			blob, e := os.ReadFile(filepath.Join(dir, "task.json"))
			if e != nil {
				t.Fatal(e)
			}
			var saved Result
			if e = json.Unmarshal(blob, &saved); e != nil {
				t.Fatal(e)
			}
			if saved.State != tc.want || saved.Finished.IsZero() {
				t.Fatal(saved)
			}
			if tc.err != nil && saved.Message != tc.err.Error() {
				t.Fatal(saved.Message)
			}
			if _, e = os.Stat(filepath.Join(dir, "ready.json")); !os.IsNotExist(e) {
				t.Fatal("state update published library")
			}
		})
	}
}
