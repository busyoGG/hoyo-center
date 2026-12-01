package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
)

// Chunk URLs are immutable/content-addressed, including compressed chunks. This
// permits Range reuse without an ETag sidecar/If-Range. Both callers still check
// decoded size and MD5 before trusting a completed spool entry.
func spoolPartial(ctx context.Context, client *http.Client, requestURL, name string) (string, error) {
	part := name + ".part"
	for attempt := 0; attempt < 2; attempt++ {
		var offset int64
		if stat, err := os.Stat(part); err == nil {
			offset = stat.Size()
		} else if !os.IsNotExist(err) {
			return "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
		if err != nil {
			return "", err
		}
		// Disable transparent gzip so offsets always refer to the stored representation.
		req.Header.Set("Accept-Encoding", "identity")
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && offset > 0 && attempt == 0 {
			resp.Body.Close()
			if err := os.Remove(part); err != nil {
				return "", err
			}
			continue
		}
		expected := resp.ContentLength
		flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		switch resp.StatusCode {
		case http.StatusOK:
			// A server ignoring Range sends the full representation: restart, never append.
		case http.StatusPartialContent:
			start, end, total, valid := chunkContentRange(resp.Header.Get("Content-Range"))
			if offset == 0 || !valid || start != offset || end != total-1 || (expected >= 0 && expected != end-start+1) {
				resp.Body.Close()
				return "", fmt.Errorf("invalid Content-Range for offset %d: %q", offset, resp.Header.Get("Content-Range"))
			}
			expected = end - start + 1
			flags = os.O_WRONLY | os.O_APPEND
		default:
			resp.Body.Close()
			return "", fmt.Errorf("GET %s failed: %s", requestURL, resp.Status)
		}
		base := offset
		if flags&os.O_TRUNC != 0 {
			base = 0
		}
		total := expected
		if total >= 0 {
			total += base
		}
		networkFrom(ctx).position(requestURL, base, total)
		f, err := os.OpenFile(part, flags, 0o644)
		if err != nil {
			resp.Body.Close()
			return "", err
		}
		var source io.Reader = resp.Body
		if expected >= 0 {
			source = io.LimitReader(resp.Body, expected+1)
		}
		source = networkReader{Reader: source, progress: networkFrom(ctx), url: requestURL}
		n, copyErr := io.CopyBuffer(f, source, make([]byte, 64*1024))
		closeErr := f.Close()
		resp.Body.Close()
		if expected >= 0 && n > expected {
			_ = os.Remove(part)
			return "", fmt.Errorf("chunk response exceeds declared range length %d", expected)
		}
		// Preserve partial bytes on transport/context failure for the next invocation.
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if expected >= 0 && n != expected {
			return "", io.ErrUnexpectedEOF
		}
		if err := os.Rename(part, name); err != nil {
			return "", err
		}
		return name, nil
	}
	return "", fmt.Errorf("chunk range retry exhausted")
}

func chunkContentRange(value string) (start, end, total int64, valid bool) {
	if !strings.HasPrefix(value, "bytes ") {
		return
	}
	span, size, ok := strings.Cut(strings.TrimPrefix(value, "bytes "), "/")
	if !ok {
		return
	}
	first, last, ok := strings.Cut(span, "-")
	if !ok {
		return
	}
	parse := func(s string) (int64, bool) {
		if s == "" || strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
			return 0, false
		}
		n, err := strconv.ParseInt(s, 10, 64)
		return n, err == nil
	}
	var a, b, c bool
	start, a = parse(first)
	end, b = parse(last)
	total, c = parse(size)
	valid = a && b && c && start <= end && end < total
	return
}
