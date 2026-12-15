package hub

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRewritePivotHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://192.168.0.1:80/", nil)
	req.Header.Set("Referer", "https://support.example.com/admin")
	req.Header.Set("Origin", "https://support.example.com")
	req.Header.Set("Authorization", "Basic secret")
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Cookie", "support_admin=abc123; support_admin_session=sess456; pivot_target=cid/http/192.168.0.1:80; JSESSIONID=xyz789")

	rewritePivotHeaders(req, "http", "192.168.0.1:80")

	if req.Host != "192.168.0.1" {
		t.Fatalf("expected Host=192.168.0.1, got %q", req.Host)
	}
	if got := req.Header.Get("Referer"); got != "http://192.168.0.1/" {
		t.Fatalf("expected rewritten Referer, got %q", got)
	}
	if got := req.Header.Get("Origin"); got != "http://192.168.0.1" {
		t.Fatalf("expected rewritten Origin, got %q", got)
	}
	if req.Header.Get("Authorization") != "" || req.Header.Get("Accept-Encoding") != "" {
		t.Fatalf("expected Authorization and Accept-Encoding to be stripped")
	}
	if got := req.Header.Get("Cookie"); got != "JSESSIONID=xyz789" {
		t.Fatalf("expected only JSESSIONID cookie, got %q", got)
	}
}

func TestResolvePivotTargetRelativeClimb(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/pivot/cid1/http/qr.htm", nil)
	req.AddCookie(&http.Cookie{Name: pivotCookieName, Value: "cid1/http/192.168.0.1:80"})

	cid, scheme, hp, sub, valid := resolvePivotTarget(req, "cid1/http/qr.htm")
	if valid {
		t.Fatalf("expected validTarget=false for climbed relative path")
	}
	if cid != "cid1" || scheme != "http" || hp != "192.168.0.1:80" || sub != "/qr.htm" {
		t.Fatalf("unexpected resolved target: %s %s %s %s", cid, scheme, hp, sub)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/admin/pivot/cid1/http/js/common.js", nil)
	req2.AddCookie(&http.Cookie{Name: pivotCookieName, Value: "cid1/http/192.168.0.1:80"})
	_, _, _, sub2, _ := resolvePivotTarget(req2, "cid1/http/js/common.js")
	if sub2 != "/js/common.js" {
		t.Fatalf("expected /js/common.js, got %q", sub2)
	}
}

func TestRewritePivotHTML(t *testing.T) {
	prefix := "/admin/pivot/cid1/http/10.0.0.222:80"
	nasHTML := []byte(`<html><head profile="http://example.com"><title>NAS</title></head></html>`)
	outNAS := string(rewritePivotHTML(nasHTML, prefix, "/cgi-bin/index.cgi"))
	if !strings.Contains(outNAS, `<head profile="http://example.com"><base href="`+prefix+`/cgi-bin/">`) {
		t.Fatalf("unexpected NAS HTML rewrite: %s", outNAS)
	}

	metaHTML := []byte(`<html><head><meta http-equiv="refresh" content="0; URL=/webpages/index.html" /></head></html>`)
	outMeta := string(rewritePivotHTML(metaHTML, prefix, "/"))
	if !strings.Contains(outMeta, `URL=`+prefix+`/webpages/index.html`) {
		t.Fatalf("expected meta refresh URL rewrite, got: %s", outMeta)
	}

	tpLinkAjax := []byte("00000\r\nid 50|1,0,0\r\ncurrentLanguage ru_RU\r\n")
	if got := string(rewritePivotHTML(tpLinkAjax, prefix, "/")); got != string(tpLinkAjax) {
		t.Fatalf("expected non-HTML text/html payload to remain untouched, got: %q", got)
	}

	noHeadHTML := []byte(`<html><body><h1>Router</h1></body></html>`)
	if got := string(rewritePivotHTML(noHeadHTML, prefix, "/")); !strings.HasPrefix(got, `<base href="`+prefix+`/">`) {
		t.Fatalf("expected base tag prepended for HTML without <head>, got: %q", got)
	}
}

func TestRewritePivotLocation(t *testing.T) {
	prefix := "/admin/pivot/cid1/http/10.0.0.216:80"
	if got := rewritePivotLocation("/login.html", "cid1", "10.0.0.216:80", prefix); got != prefix+"/login.html" {
		t.Fatalf("relative location mismatch: %q", got)
	}
	if got := rewritePivotLocation("https://10.0.0.216/DevMgmt/ProductConfigDyn.xml?a=1", "cid1", "10.0.0.216:80", prefix); got != "/admin/pivot/cid1/https/10.0.0.216:443/DevMgmt/ProductConfigDyn.xml?a=1" {
		t.Fatalf("absolute https location mismatch: %q", got)
	}
	if got := rewritePivotLocation("https://example.com/other", "cid1", "10.0.0.216:80", prefix); got != "" {
		t.Fatalf("expected empty for external host, got %q", got)
	}
}
