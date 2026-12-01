package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestNetworkBytesWeightedCacheAndLive(t *testing.T) {
	t.Setenv("HOYODOWN_SPOOL_DIR", t.TempDir())
	var output bytes.Buffer
	reporter := &progressReporter{out: &output}
	ctx := context.WithValue(context.Background(), progressKey{}, reporter)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "10")
		fmt.Fprint(w, "123")
		w.(http.Flusher).Flush()
		time.Sleep(120 * time.Millisecond)
		fmt.Fprint(w, "456")
		w.(http.Flusher).Flush()
		time.Sleep(120 * time.Millisecond)
		fmt.Fprint(w, "7890")
	}))
	defer srv.Close()
	a := asset{ChunksInfo: chunksInfo{BaseURL: srv.URL}, Chunks: []chunk{cacheOnlyChunk("small", "12", -1), cacheOnlyChunk("large", "1234567890", -1)}}
	os.WriteFile(spoolName(srv.URL+"/small"), []byte("12"), 0600)
	ctx, n := withNetworkProgress(ctx, []asset{a, a})
	if _, err := spoolChunk(ctx, srv.Client(), srv.URL+"/large"); err != nil {
		t.Fatal(err)
	}
	n.publish(true)
	dec := json.NewDecoder(&output)
	live := false
	speed := false
	for dec.More() {
		var event map[string]interface{}
		if err := dec.Decode(&event); err != nil {
			t.Fatal(err)
		}
		done := int64(event["completed"].(float64))
		total := int64(event["total"].(float64))
		if total != 12 || done > total {
			t.Fatalf("bad byte totals %v", event)
		}
		if done > 2 && done < 12 {
			live = true
		}
		if event["speed_bps"].(float64) > 0 {
			speed = true
		}
		if int64(event["reused_bytes"].(float64)) != 2 {
			t.Fatalf("bad reuse %v", event)
		}
	}
	if !live || !speed {
		t.Fatalf("live=%v speed=%v", live, speed)
	}
}
func TestNetworkRetryDoesNotCountAsReuse(t *testing.T) {
	var output bytes.Buffer
	n := &networkProgress{reporter: &progressReporter{out: &output}, entries: map[string]*networkEntry{"url": {size: 10}}, last: time.Now()}
	n.add("url", 5)
	n.position("url", 5, 10)
	n.add("url", 5)
	if n.entries["url"].done != 10 || n.entries["url"].reused != 0 {
		t.Fatal(n.entries["url"])
	}
	n.position("url", 0, 10)
	n.add("url", 10)
	if n.entries["url"].done != 10 {
		t.Fatal("retry overcount")
	}
}
