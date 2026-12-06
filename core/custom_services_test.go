package core

import (
	"bytes"
	"strings"
	"testing"
)

func TestCleanCustomService(t *testing.T) {
	settings, err := (Settings{}).WithCustomService(-1, "ブログ", " ExAmPlE.com.\nwww.example.com ", "ref, ref\n/utm_.*/")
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
		{"https://example.com./?ref=1", "https://example.com./?ref=1", false},
		{"https://example.com/?Ref=1&utm=2", "https://example.com/?Ref=1&utm=2", true},
		{"https://example.com.evil.test/?ref=1", "https://example.com.evil.test/?ref=1", false},
		{"https://other.example.com/?ref=1", "https://other.example.com/?ref=1", false},
		{"https://example.com/?ref=%ZZ", "https://example.com/?ref=%ZZ", false},
		{"https://youtube.com/watch?v=123&si=1", "https://youtube.com/watch?v=123", true},
	} {
		want := Result{test.want, test.supported, test.input != test.want}
		if got := cleanWithoutRedirectCheck(test.input, settings); got != want {
			t.Errorf("Clean(%q) = %+v, want %+v", test.input, got, want)
		}
	}
	settings.EmbeddedURLs = true
	if got := cleanWithoutRedirectCheck("こちら https://example.com/?ref=1 です。", settings); got != (Result{"こちら https://example.com/ です。", true, true}) {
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
		"ref\n/utm_.*/\n/track_[0-9]{2,4}/\n/a|ab/\n/ key with space /")
	if err != nil {
		t.Fatal(err)
	}
	service := settings.CustomService(0)
	if got := strings.Join(service.HostList(), ","); got != "example.com,www.example.com,example.org,sho.rt" {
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
		if got := cleanWithoutRedirectCheck(test.input, edited); got != want {
			t.Errorf("Clean(%q) = %+v, want %+v", test.input, got, want)
		}
	}
	for _, invalid := range []struct{ hosts, parameters string }{
		{"other.test https://www.sho.rt/abc", "ref"},
		{"other.test https://youtu.be/abc", "ref"},
		{"other.test", "/(/"},
		{"other.test", "//"},
		{"other.test", "/foo)|.*(?:bar/"},
		{"other.test", "/unclosed"},
		{"other.test", "regex: track_.*"},
		{"other.test", "ref utm_*"},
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
		{"https://example.com/?source=1&unknown=2#heading", "https://example.com/#heading"},
		{"https://example.org/?ref=1&unknown=2", "https://example.org/?unknown=2"},
		{"https://x.com/user/status/1?unknown=2", "https://x.com/user/status/1?unknown=2"},
	} {
		if got := cleanWithoutRedirectCheck(test.input, imported).Text; got != test.want {
			t.Errorf("Clean(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestCustomServiceParameterRemovalState(t *testing.T) {
	settings, err := (Settings{}).WithCustomService(-1, "Example", "example.com", "ref\n/utm_.*/\n/track_[0-9]+/")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if !settings.CustomService(0).ParameterRemoved(i) {
			t.Fatalf("legacy parameter %d should remove by default", i)
		}
	}
	legacy := EncodeSettings(settings)
	if bytes.Contains(legacy, []byte("disabledParameters")) {
		t.Fatal("legacy output unexpectedly includes disabled parameters")
	}
	for _, i := range []int{0, 1, 2} {
		settings, err = settings.WithCustomServiceParameterRemoved(0, i, false)
		if err != nil {
			t.Fatal(err)
		}
	}
	settings, err = settings.WithCustomServiceRemovedUnknown(0, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanWithoutRedirectCheck("https://example.com/?ref=1&utm_source=2&track_12=3&other=4", settings).Text; got != "https://example.com/?ref=1&utm_source=2&track_12=3" {
		t.Fatalf("disabled entries should be retained with RemoveUnknown: %s", got)
	}
	encoded := EncodeSettings(settings)
	decoded, err := DecodeSettings(encoded)
	if err != nil || !bytes.Equal(EncodeSettings(decoded), encoded) {
		t.Fatalf("state did not survive JSON round trip: %v", err)
	}
	service := decoded.CustomService(0)
	for i := range 3 {
		if service.ParameterRemoved(i) {
			t.Fatalf("parameter %d should be disabled after import", i)
		}
	}
	service.DisabledParameters[0] = "mutated"
	service.DisabledParameterRegex[1] = "mutated"
	if decoded.CustomService(0).DisabledParameters[0] != "ref" || decoded.CustomService(0).DisabledParameterRegex[1] != "track_[0-9]+" {
		t.Fatal("reading the service mutated its stored state")
	}
	updated, err := decoded.WithCustomService(0, "Renamed", "example.com", "ref source\n/track_[0-9]+/")
	if err != nil {
		t.Fatal(err)
	}
	if updated.CustomService(0).ParameterRemoved(0) || !updated.CustomService(0).ParameterRemoved(1) || updated.CustomService(0).ParameterRemoved(2) {
		t.Fatal("editor did not preserve retained state or default new entries to removal")
	}
	if got := cleanWithoutRedirectCheck("https://example.com/?ref=1&source=2&track_12=3", decoded).Text; got != "https://example.com/?ref=1&track_12=3" {
		t.Fatalf("editing modified prior settings snapshot: %s", got)
	}
	updated, err = updated.WithCustomServiceParameterRemoved(0, 0, true)
	if err != nil || !updated.CustomService(0).ParameterRemoved(0) {
		t.Fatalf("failed to restore removal: %v", err)
	}
	for _, invalid := range [][]byte{
		bytes.Replace(encoded, []byte(`"disabledParameters": [`), []byte(`"disabledParameters": ["missing",`), 1),
		bytes.Replace(encoded, []byte(`"disabledParameterRegex": [`), []byte(`"disabledParameterRegex": ["missing",`), 1),
	} {
		if _, err := DecodeSettings(invalid); err == nil {
			t.Fatal("accepted disabled entry without a corresponding rule")
		}
	}
	if _, err := updated.WithCustomServiceParameterRemoved(0, 99, false); err == nil {
		t.Fatal("accepted invalid parameter index")
	}
}

func TestDisabledCustomRuleWinsOverOverlappingRule(t *testing.T) {
	settings, err := (Settings{}).WithCustomService(-1, "Example", "example.com", "ref\n/ref|track/")
	if err != nil {
		t.Fatal(err)
	}
	settings, err = settings.WithCustomServiceParameterRemoved(0, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanWithoutRedirectCheck("https://example.com/?ref=1&track=2&other=3", settings).Text; got != "https://example.com/?ref=1&other=3" {
		t.Fatalf("disabled exact rule should keep ref despite overlapping regex: %s", got)
	}
}

func TestServiceURLPatterns(t *testing.T) {
	settings, err := (Settings{}).WithCustomService(-1, "Articles",
		`/^https://example\.com/article/[0-9]{1,2}\?/
/^https:\/\/blog\.example\.net\/post\//
short.example`, "ref\n/utm_.*/")
	if err != nil {
		t.Fatal(err)
	}
	settings, err = settings.WithCustomService(-1, "Host", "blog.example.net", "ref")
	if err != nil {
		t.Fatal(err)
	}
	settings, err = settings.WithDefaultService(YouTube, "Video",
		`/^https://youtube\.com/watch\?/
/^https://video\.example/watch\?/`, "v si")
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
		{"https://example.com/article/12?ref=1&id=2#part", "https://example.com/article/12?id=2#part", true},
		{"https://example.com/article/123?ref=1", "https://example.com/article/123?ref=1", false},
		{"https://example.com.evil.test/article/12?ref=1", "https://example.com.evil.test/article/12?ref=1", false},
		{"https://blog.example.net/post/a?utm_source=1&ref=2", "https://blog.example.net/post/a", true},
		{"https://short.example/jump?utm_source=1", "https://short.example/jump", true},
		{"https://youtube.com/watch?v=1&si=2", "https://youtube.com/watch?v=1", true},
		{"https://youtube.com/shorts/1?si=2", "https://youtube.com/shorts/1?si=2", false},
		{"https://video.example/watch?v=1&si=2", "https://video.example/watch?v=1", true},
	} {
		want := Result{test.want, test.supported, test.input != test.want}
		if got := cleanWithoutRedirectCheck(test.input, settings); got != want {
			t.Errorf("Clean(%q) = %+v, want %+v", test.input, got, want)
		}
	}
	for _, hosts := range []string{"/(/", "/unclosed", "//", "regex: example"} {
		if _, err := settings.WithCustomService(-1, "Invalid", hosts, "ref"); err == nil {
			t.Errorf("accepted invalid URL pattern %q", hosts)
		}
	}
}

func TestDomainURLPatterns(t *testing.T) {
	settings, err := (Settings{}).WithCustomService(-1, "Domains", "example.com\n*.example.net", "ref")
	if err != nil {
		t.Fatal(err)
	}
	settings, err = DecodeSettings(EncodeSettings(settings))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		input, want string
	}{
		{"HTTP://EXAMPLE.COM:80/path?ref=1#heading", "HTTP://EXAMPLE.COM:80/path#heading"},
		{"https://www.example.com/?ref=1", "https://www.example.com/?ref=1"},
		{"https://example.net?ref=1", "https://example.net"},
		{"https://shop-1.example.net?ref=1", "https://shop-1.example.net"},
		{"https://a.b.example.net?ref=1", "https://a.b.example.net"},
		{"https://evil-example.net?ref=1", "https://evil-example.net?ref=1"},
		{"https://a.example.net.evil.test?ref=1", "https://a.example.net.evil.test?ref=1"},
		{"https://a_b.example.net?ref=1", "https://a_b.example.net?ref=1"},
	} {
		if got := cleanWithoutRedirectCheck(test.input, settings); got.Text != test.want || got.Supported != (test.input != test.want) {
			t.Errorf("Clean(%q) = %+v, want %q", test.input, got, test.want)
		}
	}
	for _, invalid := range []string{"*example.net", "*.*.example.net", "example.*.net", "*."} {
		if _, err := settings.WithCustomService(-1, "Invalid", invalid, "ref"); err == nil {
			t.Errorf("accepted invalid domain %q", invalid)
		}
	}
}

func TestLegacyPrefixMigration(t *testing.T) {
	legacy := Settings{
		custom: []CustomService{{
			Name: "Example", Host: "example.com",
			Parameters:         []string{"with.dot_*", "keep_*"},
			DisabledParameters: []string{"keep_*"},
			ParameterRegex:     []string{"track_[0-9]+"},
			RemoveUnknown:      true,
		}},
	}
	legacy.defaultService[X] = &CustomService{
		Name: "X", Host: "x.com", Parameters: []string{"utm_*"},
	}
	settings, err := DecodeSettings(EncodeSettings(legacy))
	if err != nil {
		t.Fatal(err)
	}
	service := settings.CustomService(0)
	if len(service.Parameters) != 0 || len(service.ParameterRegex) != 3 || service.ParameterRemoved(2) {
		t.Fatalf("unexpected migrated settings: %+v", service)
	}
	input := "https://example.com/?with.dot_a=1&keep_a=2&track_12=3"
	if got := cleanWithoutRedirectCheck(input, settings).Text; got != "https://example.com/?keep_a=2" {
		t.Errorf("legacy enablement was lost: %s", got)
	}
	settings, err = settings.WithCustomServiceRemovedUnknown(0, false)
	if err != nil {
		t.Fatal(err)
	}
	input = "https://example.com/?with.dot_a=1&withXdot_a=2&track_12=3"
	if got := cleanWithoutRedirectCheck(input, settings).Text; got != "https://example.com/?withXdot_a=2" {
		t.Errorf("legacy prefix changed meaning: %s", got)
	}
	if got := cleanWithoutRedirectCheck("https://x.com/?UTM_Source=1", settings).Text; got != "https://x.com/" {
		t.Errorf("legacy built-in prefix lost case-insensitive matching: %s", got)
	}
}
