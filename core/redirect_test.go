package core

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPublicAddressesRejectsUnsafeURLs(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{"plain HTTP", "http://example.com/path"},
		{"credentials", "https://user:pass@example.com/path"},
		{"nonstandard port", "https://example.com:8443/path"},
		{"loopback", "https://127.0.0.1/path"},
		{"private IPv4", "https://192.168.1.5/path"},
		{"link local IPv4", "https://169.254.1.1/path"},
		{"shared address space", "https://100.64.0.1/path"},
		{"loopback IPv6", "https://[::1]/path"},
		{"single label hostname", "https://intranet/path"},
		{"local hostname", "https://printer.local/path"},
		{"malformed query escape", "https://example.com/?x=%zz"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			uri, err := url.Parse(test.url)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := publicAddresses(t.Context(), uri); err == nil {
				t.Fatalf("publicAddresses(%q) unexpectedly succeeded", test.url)
			}
		})
	}
}

func TestPublicAddressesAcceptsPublicIPLiteral(t *testing.T) {
	uri, err := url.Parse("https://8.8.8.8/path")
	if err != nil {
		t.Fatal(err)
	}
	addresses, err := publicAddresses(t.Context(), uri)
	if err != nil {
		t.Fatalf("publicAddresses returned error: %v", err)
	}
	if len(addresses) != 1 || !addresses[0].Equal(net.ParseIP("8.8.8.8")) {
		t.Fatalf("publicAddresses returned %v, want 8.8.8.8", addresses)
	}
}

func TestIsAuthenticationURL(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"https://www.instagram.com/accounts/login/?next=%2F", true},
		{"https://instagram.com/challenge/123/", true},
		{"https://instagram.com/checkpoint/123/", true},
		{"https://instagram.com/p/ABC/", false},
		{"https://example.com/accounts/login/", true},
		{"https://accounts.google.com/o/oauth2/auth", true},
		{"https://login.microsoftonline.com/tenant/authorize", true},
		{"https://example.com/oauth/authorize", true},
		{"https://example.com/callback?code=secret", true},
		{"https://example.com/share?token=public-share-id", false},
		{"https://l.instagram.com/?u=https%3A%2F%2Fexample.com", false},
		{"https://l.instagram.com/l.php?u=https%3A%2F%2Fexample.com", false},
	}
	for _, test := range tests {
		t.Run(test.url, func(t *testing.T) {
			uri, err := url.Parse(test.url)
			if err != nil {
				t.Fatal(err)
			}
			if got := isAuthenticationURL(uri); got != test.want {
				t.Fatalf("isAuthenticationURL(%q) = %t, want %t", test.url, got, test.want)
			}
		})
	}
}

func TestIsPublicIPRejectsSpecialUseAddresses(t *testing.T) {
	addresses := []string{
		"0.1.2.3", "10.0.0.1", "100.64.0.1", "127.0.0.1", "169.254.1.1",
		"172.16.0.1", "192.0.2.1", "192.168.0.1", "198.18.0.1", "198.51.100.1",
		"203.0.113.1", "224.0.0.1", "240.0.0.1", "::", "::1", "fe80::1", "fc00::1",
		"2001:db8::1", "2001::1", "2002::1", "64:ff9b::808:808",
	}
	for _, address := range addresses {
		t.Run(address, func(t *testing.T) {
			if isPublicIP(net.ParseIP(address)) {
				t.Fatalf("isPublicIP(%q) unexpectedly returned true", address)
			}
		})
	}
}

func TestRedirectClientUsesTLSWithoutForwardingCredentials(t *testing.T) {
	requestErrors := make(chan error, 1)
	reportRequestError := func(err error) {
		select {
		case requestErrors <- err:
		default:
		}
	}
	var tlsServerURL string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			if r.Header.Get("Cookie") != "" {
				reportRequestError(fmt.Errorf("initial request included Cookie header"))
			}
			w.Header().Add("Set-Cookie", "session=private; Path=/")
			http.Redirect(w, r, "/finish", http.StatusFound)
		case "/finish":
			if r.Header.Get("Cookie") != "" || r.Header.Get("Referer") != "" {
				reportRequestError(fmt.Errorf("redirect included Cookie %q or Referer %q", r.Header.Get("Cookie"), r.Header.Get("Referer")))
			}
			w.WriteHeader(http.StatusOK)
		case "/downgrade":
			http.Redirect(w, r, strings.Replace(tlsServerURL, "https://", "http://", 1), http.StatusFound)
		}
	}))
	defer server.Close()
	tlsServerURL = server.URL + "/landing"

	transport := server.Client().Transport.(*http.Transport).Clone()
	defer transport.CloseIdleConnections()
	resolveAndPin := func(uri *url.URL) error {
		if uri.Scheme != "https" || uri.Host != strings.TrimPrefix(server.URL, "https://") {
			return fmt.Errorf("unexpected redirect target %s", uri)
		}
		return nil
	}
	client := newRedirectClient(transport, resolveAndPin)

	startURI, err := url.Parse(server.URL + "/start#original%2Ffragment")
	if err != nil {
		t.Fatal(err)
	}
	if err := resolveAndPin(startURI); err != nil {
		t.Fatal(err)
	}
	response, err := client.Get(startURI.String())
	if err != nil {
		if strings.Contains(err.Error(), "forbidden by its access permissions") {
			t.Skipf("sandbox does not allow local TLS connections: %v", err)
		}
		t.Fatalf("redirect chain failed: %v", err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("final status = %d, want %d", response.StatusCode, http.StatusOK)
	}
	select {
	case err := <-requestErrors:
		t.Fatal(err)
	default:
	}
	if got := response.Request.URL.RawFragment; got != "original%2Ffragment" {
		t.Fatalf("final raw fragment = %q, want original%%2Ffragment", got)
	}

	downgradeURI, err := url.Parse(server.URL + "/downgrade")
	if err != nil {
		t.Fatal(err)
	}
	if err := resolveAndPin(downgradeURI); err != nil {
		t.Fatal(err)
	}
	if response, err := client.Get(downgradeURI.String()); err == nil {
		response.Body.Close()
		t.Fatal("HTTP downgrade unexpectedly succeeded")
	}
}
