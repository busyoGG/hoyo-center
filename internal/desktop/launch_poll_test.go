package desktop

import (
	"errors"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/launch"
)

func TestLaunchPollOnlyRefreshesChangedState(t *testing.T) {
	s := newLaunchUIState()
	revisions := map[string]uint64{"nap": 0}
	result := func(state launch.State) map[string]launchPollResult {
		return map[string]launchPollResult{"nap": {
			session: &launch.Session{ID: "test", State: state},
			summary: launch.Summary{Days: map[string]int64{"2026-12-06": 100}},
		}}
	}
	if !s.applyPoll(revisions, nil, result(launch.Running)) {
		t.Fatal("initial state must refresh")
	}
	if s.applyPoll(revisions, nil, result(launch.Running)) {
		t.Fatal("unchanged values must not refresh, even with new pointers")
	}
	if !s.applyPoll(revisions, nil, result(launch.Exited)) {
		t.Fatal("game exit must refresh")
	}
	s.pending["nap"] = true
	if s.applyPoll(revisions, nil, result(launch.Running)) {
		t.Fatal("pending operation must ignore stale poll")
	}
	s.pending["nap"] = false
	s.revision["nap"]++
	if s.applyPoll(revisions, nil, result(launch.Running)) {
		t.Fatal("old revision must not overwrite new state")
	}
	if !s.applyPoll(revisions, errors.New("offline"), nil) {
		t.Fatal("service error must refresh")
	}
	if s.applyPoll(revisions, errors.New("offline"), nil) {
		t.Fatal("same service error must not refresh")
	}
}
