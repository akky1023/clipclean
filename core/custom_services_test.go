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
		{"https://user@example.net/test", "ref"},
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

func TestCustomServiceWithMultipleHostsAndRegex(t *testing.T) {
	settings, err := (Settings{}).WithCustomService(-1, "ブログ",
		"example.com, www.example.com example.org\nhttps://sho.rt/abc?campaign=a,b",
		"ref, utm_*\nregex: track_[0-9]{2,4}\nregex: a|ab\nregex:  key with space ")
	if err != nil {
		t.Fatal(err)
	}
	service := settings.CustomService(0)
	if got := strings.Join(service.HostList(), ","); got != "example.com,example.org,sho.rt" {
		t.Fatalf("unexpected host list: %s", got)
	}
	snapshot := EncodeSettings(settings)
	imported, err := DecodeSettings(snapshot)
	if err != nil || !bytes.Equal(EncodeSettings(imported), snapshot) {
		t.Fatalf("settings round trip: %v", err)
	}
	service = imported.CustomService(0)
	edited, err := imported.WithCustomService(0, service.Name, strings.Join(service.HostList(), "\r\n"),
		strings.Join(service.ParameterEntries(), "\r\n"))
	if err != nil || !bytes.Equal(EncodeSettings(edited), snapshot) {
		t.Fatalf("editor round trip: %v", err)
	}
	for _, test := range []struct {
		input, want string
		supported   bool
	}{
		{"https://www.example.com/?ref=1&track_%31%32=2&track_12345=3&mytrack_12=4", "https://www.example.com/?track_12345=3&mytrack_12=4", true},
		{"https://example.org/?a=1&ab=2&abc=3&+key+with+space+=4&key+with+space=5", "https://example.org/?abc=3&key+with+space=5", true},
		{"https://sho.rt/xyz?utm_source=1&track_987=2#part", "https://sho.rt/xyz#part", true},
		{"https://b/?ref=1", "https://b/?ref=1", false},
		{"https://sho.rt.example.com/?ref=1", "https://sho.rt.example.com/?ref=1", false},
	} {
		want := Result{test.want, test.supported, test.input != test.want}
		if got := Clean(test.input, edited); got != want {
			t.Errorf("Clean(%q) = %+v, want %+v", test.input, got, want)
		}
	}
	for _, invalid := range []struct{ hosts, parameters string }{
		{"other.test https://www.sho.rt/abc", "ref"},
		{"other.test https://youtu.be/abc", "ref"},
		{"other.test", "regex: ("},
		{"other.test", "regex: "},
		{"other.test", "regex: foo)|.*(?:bar"},
	} {
		if _, err := imported.WithCustomService(-1, "別のサービス", invalid.hosts, invalid.parameters); err == nil {
			t.Errorf("accepted invalid service: %+v", invalid)
		}
	}
	for _, invalid := range [][]byte{
		bytes.Replace(snapshot, []byte(`"track_[0-9]{2,4}"`), []byte(`"("`), 1),
		bytes.Replace(snapshot, []byte("\n  ]"), []byte(`,{"name":"別のサービス","host":"www.sho.rt","parameters":["ref"]}]`), 1),
	} {
		if _, err := DecodeSettings(invalid); err == nil {
			t.Error("accepted an invalid settings file")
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
