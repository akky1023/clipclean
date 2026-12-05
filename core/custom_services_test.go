package core

import (
	"bytes"
	"strings"
	"testing"
)

func TestCleanCustomService(t *testing.T) {
	settings, err := (Settings{}).WithCustomService(-1, "ブログ", " ExAmPlE.com. ", "ref, utm_* ref")
	if err != nil {
		t.Fatal(err)
	}
	settings, err = DecodeSettings(EncodeSettings(settings))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		input, want string
		supported   bool
	}{
		{"https://www.example.com/a?%72ef=1&utm_source=x&id=a%20b&ref=2#heading", "https://www.example.com/a?id=a%20b#heading", true},
		{"https://example.com./?ref=1", "https://example.com./", true},
		{"https://example.com/?Ref=1&utm=2", "https://example.com/?Ref=1&utm=2", true},
		{"https://example.com.evil.test/?ref=1", "https://example.com.evil.test/?ref=1", false},
		{"https://other.example.com/?ref=1", "https://other.example.com/?ref=1", false},
		{"https://example.com/?ref=%ZZ", "https://example.com/?ref=%ZZ", false},
		{"https://youtube.com/watch?v=123&si=1", "https://youtube.com/watch?v=123", true},
	} {
		want := Result{test.want, test.supported, test.input != test.want}
		if got := Clean(test.input, settings); got != want {
			t.Errorf("Clean(%q) = %+v, want %+v", test.input, got, want)
		}
	}
	settings.EmbeddedURLs = true
	if got := Clean("こちら https://example.com/?ref=1 です。", settings); got != (Result{"こちら https://example.com/ です。", true, true}) {
		t.Errorf("Clean with embedded URLs = %+v", got)
	}
}

func TestCustomServiceSettings(t *testing.T) {
	initial := Settings{}
	settings, err := initial.WithCustomService(-1, " ブログ ", "Example.com", "ref")
	if err != nil {
		t.Fatal(err)
	}
	if initial.CustomServiceCount() != 0 || settings.CustomService(0).Name != "ブログ" {
		t.Fatal("add modified the old snapshot or failed to normalize the name")
	}
	for _, test := range []struct{ host, parameters string }{
		{"www.example.com", "ref"},
		{"https://example.net/test", "ref"},
		{"youtube.com", "v"},
		{"google.com", "q"},
		{"example.net", "*"},
		{"example.net", "?ref=1"},
		{"example.net", ""},
		{"example.net", strings.Repeat("a", MaxSettingsBytes)},
	} {
		if _, err := settings.WithCustomService(-1, "追加", test.host, test.parameters); err == nil {
			t.Errorf("accepted invalid input for host %q with %d bytes of parameters", test.host, len(test.parameters))
		}
	}
	settings.CustomService(0).Parameters[0] = "mutated"
	updated, err := settings.WithCustomService(0, "編集後", "www.example.com", "source")
	if err != nil {
		t.Fatal(err)
	}
	if settings.CustomService(0).Parameters[0] != "ref" || updated.CustomService(0).Parameters[0] != "source" {
		t.Fatal("editing or reading parameters modified the old snapshot")
	}
	if got := updated.WithoutCustomService(0); got.CustomServiceCount() != 0 || !bytes.Equal(EncodeSettings(got), EncodeSettings(initial)) {
		t.Fatal("removing the last custom service did not restore the original settings")
	}
	encoded := EncodeSettings(settings)
	for _, invalid := range [][]byte{
		bytes.Replace(encoded, []byte(`"customServices": [`), []byte(`"customServices": {`), 1),
		bytes.Replace(encoded, []byte(`"ref"`+"\n"), []byte(`"ref other"`+"\n"), 1),
	} {
		if _, err := DecodeSettings(invalid); err == nil {
			t.Error("accepted invalid custom services in a settings file")
		}
	}
}

func TestRemoveUnknownPerCustomService(t *testing.T) {
	settings, err := (Settings{}).WithCustomService(-1, "First", "example.com", "ref")
	if err != nil {
		t.Fatal(err)
	}
	settings, err = settings.WithCustomService(-1, "Second", "example.org", "ref")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := DecodeSettings(EncodeSettings(settings))
	if err != nil || legacy.CustomService(0).RemoveUnknown {
		t.Fatalf("old custom service should default to keeping unknown parameters: %v", err)
	}
	enabled, err := legacy.WithCustomServiceRemovedUnknown(0, true)
	if err != nil {
		t.Fatal(err)
	}
	if legacy.CustomService(0).RemoveUnknown {
		t.Fatal("enabling the option modified the old snapshot")
	}
	enabled, err = enabled.WithCustomService(0, "Renamed", "example.com", "source")
	if err != nil {
		t.Fatal(err)
	}
	imported, err := DecodeSettings(EncodeSettings(enabled))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ input, want string }{
		{"https://www.example.com/?source=1&unknown=2#heading", "https://www.example.com/#heading"},
		{"https://example.org/?ref=1&unknown=2", "https://example.org/?unknown=2"},
		{"https://x.com/user/status/1?unknown=2", "https://x.com/user/status/1?unknown=2"},
	} {
		if got := Clean(test.input, imported).Text; got != test.want {
			t.Errorf("Clean(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}
