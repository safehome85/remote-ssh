package hub

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

type pivotClient struct {
	mu        sync.Mutex
	sshCli    *ssh.Client
	transport *http.Transport
	name      string
}

type pivotPool struct {
	mu      sync.Mutex
	clients map[string]*pivotClient
}

func newPivotPool() *pivotPool {
	return &pivotPool{clients: make(map[string]*pivotClient)}
}

func (p *pivotPool) get(s *Server, clientID string) (*http.Transport, string, error) {
	p.mu.Lock()
	pc, ok := p.clients[clientID]
	if !ok {
		pc = &pivotClient{}
		p.clients[clientID] = pc
	}
	p.mu.Unlock()

	pc.mu.Lock()
	defer pc.mu.Unlock()
	if pc.sshCli != nil && pc.transport != nil {
		return pc.transport, pc.name, nil
	}

	cli, info, err := s.dialClientSSH(clientID)
	if err != nil {
		return nil, "", err
	}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := cli.Dial("tcp", addr)
			if err != nil {
				pc.invalidate(cli)
				return nil, err
			}
			return conn, nil
		},
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
			MinVersion:         tls.VersionTLS10,
		},
		MaxConnsPerHost:       16,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}
	pc.sshCli = cli
	pc.transport = tr
	pc.name = info.Name
	go func() {
		_ = cli.Wait()
		pc.invalidate(cli)
	}()
	return tr, info.Name, nil
}

func (pc *pivotClient) invalidate(cli *ssh.Client) {
	pc.mu.Lock()
	if pc.sshCli == cli {
		pc.sshCli = nil
		if pc.transport != nil {
			pc.transport.CloseIdleConnections()
			pc.transport = nil
		}
		_ = cli.Close()
	}
	pc.mu.Unlock()
}

const pivotCookieName = "pivot_target"

// handleLANPivot proxies HTTP/HTTPS requests to a LAN device behind a connected agent:
// /admin/pivot/{clientID}/{scheme}/{hostPort}/{rest...}
func (s *Server) handleLANPivot(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	rest := strings.TrimPrefix(r.URL.Path, "/admin/pivot/")
	clientID, scheme, hostPort, subPath, validTarget := resolvePivotTarget(r, rest)
	if clientID == "" || scheme == "" || hostPort == "" {
		http.Error(w, "usage: /admin/pivot/{clientID}/{http|https}/{host:port}/", http.StatusBadRequest)
		return
	}

	if validTarget {
		http.SetCookie(w, &http.Cookie{
			Name:     pivotCookieName,
			Value:    fmt.Sprintf("%s/%s/%s", clientID, scheme, hostPort),
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
	}

	s.servePivot(w, r, clientID, scheme, hostPort, subPath)
}

func resolvePivotTarget(r *http.Request, rest string) (clientID, scheme, hostPort, subPath string, validTarget bool) {
	parts := strings.SplitN(rest, "/", 4)
	if len(parts) >= 3 && (parts[1] == "http" || parts[1] == "https") {
		if _, _, err := net.SplitHostPort(parts[2]); err == nil {
			sub := "/"
			if len(parts) == 4 {
				sub = "/" + parts[3]
			}
			return parts[0], parts[1], parts[2], sub, true
		}
	}

	// Handle relative "../" paths that climbed out of /{host:port}/ or /{scheme}/
	c, err := r.Cookie(pivotCookieName)
	if err != nil || c.Value == "" {
		return "", "", "", "", false
	}
	cParts := strings.SplitN(c.Value, "/", 3)
	if len(cParts) != 3 || parts[0] != cParts[0] {
		return "", "", "", "", false
	}
	if len(parts) >= 2 && (parts[1] == "http" || parts[1] == "https") {
		if len(parts) == 2 {
			return cParts[0], cParts[1], cParts[2], "/", false
		}
		if len(parts) == 3 {
			return cParts[0], cParts[1], cParts[2], "/" + parts[2], false
		}
		return cParts[0], cParts[1], cParts[2], "/" + parts[2] + "/" + parts[3], false
	}
	sub := "/" + strings.Join(parts[1:], "/")
	return cParts[0], cParts[1], cParts[2], sub, false
}

func (s *Server) tryPivotFallback(w http.ResponseWriter, r *http.Request) bool {
	c, err := r.Cookie(pivotCookieName)
	if err != nil || c.Value == "" {
		return false
	}
	if !s.requireAdmin(w, r) {
		return true
	}
	parts := strings.SplitN(c.Value, "/", 3)
	if len(parts) != 3 {
		return false
	}
	s.servePivot(w, r, parts[0], parts[1], parts[2], r.URL.Path)
	return true
}

func (s *Server) servePivot(w http.ResponseWriter, r *http.Request, clientID, scheme, hostPort, subPath string) {
	tr, name, err := s.pivot.get(s, clientID)
	if err != nil {
		log.Printf("pivot dial %s error: %v", clientID, err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	targetURL, _ := url.Parse(fmt.Sprintf("%s://%s", scheme, hostPort))
	proxy := &httputil.ReverseProxy{
		Transport: tr,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(targetURL)
			pr.Out.URL.Path = subPath
			pr.Out.URL.RawPath = ""
			rewritePivotHeaders(pr.Out, scheme, hostPort)
		},
		ErrorHandler: func(rw http.ResponseWriter, req *http.Request, err error) {
			log.Printf("pivot proxy %s %s%s error: %v", req.Method, hostPort, subPath, err)
			http.Error(rw, fmt.Sprintf("LAN Pivot upstream error (%s://%s%s): %v", scheme, hostPort, subPath, err), http.StatusBadGateway)
		},
	}

	prefix := fmt.Sprintf("/admin/pivot/%s/%s/%s", clientID, scheme, hostPort)
	proxy.ModifyResponse = func(resp *http.Response) error {
		if resp.StatusCode >= 400 {
			log.Printf("pivot %s %s%s -> %d", r.Method, hostPort, subPath, resp.StatusCode)
		}
		if loc := resp.Header.Get("Location"); loc != "" {
			if rewritten := rewritePivotLocation(loc, clientID, hostPort, prefix); rewritten != "" {
				resp.Header.Set("Location", rewritten)
			}
		}
		ct := strings.ToLower(resp.Header.Get("Content-Type"))
		if strings.Contains(ct, "text/html") && resp.Body != nil {
			body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
			_ = resp.Body.Close()
			if err == nil || len(body) > 0 {
				body = rewritePivotHTML(body, prefix, subPath)
			}
			resp.Body = io.NopCloser(bytes.NewReader(body))
			resp.ContentLength = int64(len(body))
			resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
			resp.Header.Set("Cache-Control", "no-store")
		}
		return nil
	}

	s.registry.AddAudit("LAN_PIVOT", name, clientIP(r), targetURL.String()+subPath)
	proxy.ServeHTTP(w, r)
}

func rewritePivotLocation(loc, clientID, hostPort, prefix string) string {
	if strings.HasPrefix(loc, "/") {
		return prefix + loc
	}
	u, err := url.Parse(loc)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	targetHost, _, err := net.SplitHostPort(hostPort)
	if err != nil {
		targetHost = hostPort
	}
	locHost := u.Hostname()
	if !strings.EqualFold(locHost, targetHost) {
		return ""
	}
	locPort := u.Port()
	if locPort == "" {
		if u.Scheme == "https" {
			locPort = "443"
		} else {
			locPort = "80"
		}
	}
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	if u.RawQuery != "" {
		p += "?" + u.RawQuery
	}
	return fmt.Sprintf("/admin/pivot/%s/%s/%s:%s%s", clientID, u.Scheme, locHost, locPort, p)
}

var (
	reHeadOpen    = regexp.MustCompile(`(?i)<head(?:\s[^>]*)?>`)
	reHTMLDoc     = regexp.MustCompile(`(?i)<(?:!doctype\s+html|html|frameset|body)(?:\s|>|$)`)
	reMetaRefresh = regexp.MustCompile(`(?i)(<meta[^>]+http-equiv\s*=\s*["']?refresh["']?[^>]+url\s*=\s*)(/[^"'\s>]*)`)
)

func rewritePivotHTML(body []byte, prefix, subPath string) []byte {
	headLoc := reHeadOpen.FindIndex(body)
	if headLoc == nil && !reHTMLDoc.Match(body) {
		// Some devices (e.g. TP-Link AJAX APIs) return plain-text or JSON payloads
		// with Content-Type: text/html; do not prepend <base> to non-HTML responses.
		return body
	}
	dir := "/"
	if subPath != "" && subPath != "/" {
		if strings.HasSuffix(subPath, "/") {
			dir = subPath
		} else if idx := strings.LastIndex(subPath, "/"); idx >= 0 {
			dir = subPath[:idx+1]
		}
	}
	baseTag := fmt.Sprintf(`<base href="%s%s">`, prefix, dir)
	out := reMetaRefresh.ReplaceAll(body, []byte("${1}"+prefix+"${2}"))
	if loc := reHeadOpen.FindIndex(out); loc != nil {
		res := make([]byte, 0, len(out)+len(baseTag))
		res = append(res, out[:loc[1]]...)
		res = append(res, baseTag...)
		res = append(res, out[loc[1]:]...)
		return res
	}
	return append([]byte(baseTag), out...)
}

func rewritePivotHeaders(req *http.Request, scheme, hostPort string) {
	cleanHost := hostPort
	if scheme == "http" {
		cleanHost = strings.TrimSuffix(cleanHost, ":80")
	} else if scheme == "https" {
		cleanHost = strings.TrimSuffix(cleanHost, ":443")
	}
	req.Host = cleanHost
	req.Header.Del("Accept-Encoding")
	req.Header.Del("Authorization")
	req.Header.Del("If-None-Match")
	req.Header.Del("If-Modified-Since")
	for _, h := range []string{
		"X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-Ip",
		"Via", "Forwarded", "X-Forwarded-Port", "X-Forwarded-Server",
		"Cf-Connecting-Ip", "Cf-Ipcountry", "Cf-Ray", "Cf-Visitor", "Cdn-Loop", "True-Client-Ip",
	} {
		req.Header.Del(h)
	}
	req.Header.Set("Referer", fmt.Sprintf("%s://%s/", scheme, cleanHost))
	if req.Header.Get("Origin") != "" {
		req.Header.Set("Origin", fmt.Sprintf("%s://%s", scheme, cleanHost))
	}
	if rawCookie := req.Header.Get("Cookie"); rawCookie != "" {
		var kept []string
		for _, part := range strings.Split(rawCookie, ";") {
			p := strings.TrimSpace(part)
			if p == "" || strings.HasPrefix(p, "support_admin") || strings.HasPrefix(p, pivotCookieName+"=") {
				continue
			}
			kept = append(kept, p)
		}
		if len(kept) > 0 {
			req.Header.Set("Cookie", strings.Join(kept, "; "))
		} else {
			req.Header.Del("Cookie")
		}
	}
}
