package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
)

const redirectTimeout = 8 * time.Second

// resolveRedirect returns the final URL after following a small number of
// secure, unauthenticated redirects. On any failure, callers should keep the
// original URL.
func resolveRedirect(ctx context.Context, uri *url.URL) (*url.URL, error) {
	if uri == nil {
		return nil, errors.New("missing URL")
	}
	if isAuthenticationURL(uri) {
		return nil, errors.New("authentication URL")
	}

	ctx, cancel := context.WithTimeout(ctx, redirectTimeout)
	defer cancel()

	var (
		mu   sync.RWMutex
		pins = make(map[string][]net.IP)
	)
	resolveAndPin := func(target *url.URL) error {
		ips, err := publicAddresses(ctx, target)
		if err != nil {
			return err
		}
		mu.Lock()
		pins[normalizedHostname(target.Hostname())] = ips
		mu.Unlock()
		return nil
	}
	if err := resolveAndPin(uri); err != nil {
		return nil, err
	}

	transport := &http.Transport{
		Proxy:                  nil,
		ForceAttemptHTTP2:      true,
		TLSHandshakeTimeout:    4 * time.Second,
		ResponseHeaderTimeout:  4 * time.Second,
		MaxResponseHeaderBytes: 1 << 20,
		TLSClientConfig:        nil, // Keep Go's normal certificate and hostname verification.
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil || port != "443" {
				return nil, errors.New("redirect target must use HTTPS port 443")
			}
			mu.RLock()
			ips := append([]net.IP(nil), pins[normalizedHostname(host)]...)
			mu.RUnlock()
			if len(ips) == 0 {
				return nil, errors.New("redirect target was not validated")
			}
			var lastErr error
			for _, ip := range ips {
				conn, err := (&net.Dialer{Timeout: 4 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
	}
	defer transport.CloseIdleConnections()

	client := newRedirectClient(transport, resolveAndPin)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri.String(), nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("redirect check received HTTP %d", response.StatusCode)
	}
	if response.Request == nil || response.Request.URL == nil {
		return nil, errors.New("redirect check returned no final URL")
	}
	finalURL := *response.Request.URL
	return &finalURL, nil
}

func newRedirectClient(transport *http.Transport, resolveAndPin func(*url.URL) error) *http.Client {
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			req.Header.Del("Referer")
			location := ""
			if req.Response != nil {
				location = req.Response.Header.Get("Location")
			}
			if len(via) > 0 && req.URL.Fragment == "" && !strings.Contains(location, "#") {
				req.URL.Fragment = via[len(via)-1].URL.Fragment
				req.URL.RawFragment = via[len(via)-1].URL.RawFragment
			}
			if req.URL.Scheme != "https" {
				return errors.New("redirect target must use HTTPS")
			}
			if isAuthenticationURL(req.URL) {
				return errors.New("redirected to authentication URL")
			}
			return resolveAndPin(req.URL)
		},
	}
}

func publicAddresses(ctx context.Context, uri *url.URL) ([]net.IP, error) {
	if uri.Scheme != "https" || uri.User != nil || uri.Hostname() == "" {
		return nil, errors.New("redirect target must be an HTTPS URL without credentials")
	}
	if _, err := url.QueryUnescape(uri.RawQuery); err != nil {
		return nil, errors.New("redirect target has malformed query escapes")
	}
	if uri.Port() != "" && uri.Port() != "443" {
		return nil, errors.New("redirect target must use HTTPS port 443")
	}
	host := normalizedHostname(uri.Hostname())
	if host == "" {
		return nil, errors.New("redirect target must have a public hostname")
	}
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicIP(ip) {
			return nil, errors.New("redirect target is not a public address")
		}
		return []net.IP{ip}, nil
	}
	if strings.HasSuffix(host, ".local") || !strings.Contains(host, ".") {
		return nil, errors.New("redirect target must have a public hostname")
	}

	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve redirect hostname: %w", err)
	}
	if len(addresses) == 0 {
		return nil, errors.New("redirect hostname has no addresses")
	}
	ips := make([]net.IP, 0, len(addresses))
	for _, address := range addresses {
		if !isPublicIP(address.IP) {
			return nil, errors.New("redirect hostname resolves to a non-public address")
		}
		ips = append(ips, append(net.IP(nil), address.IP...))
	}
	return ips, nil
}

func isPublicIP(ip net.IP) bool {
	address, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() || address.IsMulticast() || address.IsUnspecified() {
		return false
	}
	for _, block := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
	} {
		prefix := netip.MustParsePrefix(block)
		if prefix.Contains(address) {
			return false
		}
	}
	if address.Is6() && !netip.MustParsePrefix("2000::/3").Contains(address) {
		return false
	}
	return true
}

func normalizedHostname(host string) string {
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

func isAuthenticationURL(uri *url.URL) bool {
	if uri == nil {
		return false
	}
	host := normalizedHostname(uri.Hostname())
	query, err := url.ParseQuery(uri.RawQuery)
	if err != nil {
		return true
	}
	for key := range query {
		switch strings.ToLower(key) {
		case "access_token", "id_token", "refresh_token", "password", "passwd", "pwd", "client_secret", "authorization", "auth", "session", "sessionid", "session_id", "sid", "jwt", "secret", "credential", "credentials", "oauth_token", "assertion", "samlresponse", "code":
			return true
		}
	}
	path := strings.ToLower(strings.TrimSuffix(uri.Path, "/"))
	if host == "accounts.google.com" || strings.HasSuffix(host, ".accounts.google.com") ||
		host == "login.microsoftonline.com" || strings.HasSuffix(host, ".login.microsoftonline.com") {
		return true
	}
	if strings.HasPrefix(path, "/login") || strings.HasPrefix(path, "/accounts/login") || strings.HasPrefix(path, "/signin") ||
		strings.HasPrefix(path, "/sign-in") || strings.HasPrefix(path, "/oauth/authorize") ||
		strings.HasPrefix(path, "/oauth2/authorize") || strings.HasPrefix(path, "/authorize") {
		return true
	}
	if host == "instagram.com" || strings.HasSuffix(host, ".instagram.com") || host == "instagr.am" || strings.HasSuffix(host, ".instagr.am") {
		return strings.HasPrefix(path, "/accounts/login") || strings.HasPrefix(path, "/challenge") || strings.HasPrefix(path, "/checkpoint")
	}
	return false
}
