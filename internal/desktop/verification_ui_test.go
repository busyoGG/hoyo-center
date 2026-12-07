package desktop

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestVerificationDocument(t *testing.T) {
	address, closeDocument, err := newVerificationDocument()
	if err != nil {
		t.Fatal(err)
	}
	defer closeDocument()
	if !strings.HasPrefix(address, "http://127.0.0.1:") {
		t.Fatal("not loopback")
	}
	resp, err := http.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.Header.Get("Cache-Control") != "no-store" || !strings.Contains(string(b), "正在加载官方验证组件") {
		t.Fatal("invalid verification page")
	}
	if strings.Contains(string(b), "cookie") || strings.Contains(string(b), "stoken") {
		t.Fatal("static document must not contain credentials")
	}
	if !strings.Contains(string(b), "opacity:1!important") {
		t.Fatal("WebKit initial-frame visibility regression")
	}
	if !strings.Contains(verificationScript("{}"), "https:true") {
		t.Fatal("SDK must use HTTPS")
	}
	closeDocument()
	if r, err := http.Get(address); err == nil {
		r.Body.Close()
		t.Fatal("document still served after close")
	}
}
