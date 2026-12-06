package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCommonServiceUTMDefaultAndToggle(t *testing.T) {
	settings := Settings{}
	var err error
	settings, err = settings.WithCustomService(-1, "Own", "own.example", "ref")
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		"https://example.test/?utm_source=x&keep=1",
		"https://x.com/?utm_source=x&keep=1",
		"https://instagram.com/p/a/?utm_source=x&keep=1",
		"https://own.example/?utm_source=x&keep=1",
	} {
		if got := cleanWithoutRedirectCheck(input, settings).Text; strings.Contains(got, "utm_source") {
			t.Errorf("default common UTM rule did not remove from %s: %s", input, got)
		}
	}

	service := settings.CommonService()
	if len(service.ParameterEntries()) != 1 || service.ParameterEntries()[0] != "/"+utmRegex+"/" || !service.ParameterRemoved(0) {
		t.Fatalf("default common entries = %#v", service.ParameterEntries())
	}
	off, err := settings.WithCommonServiceParameterRemoved(0, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		"https://example.test/?utm_source=x&keep=1",
		"https://x.com/?utm_source=x&keep=1",
		"https://own.example/?utm_source=x&keep=1",
	} {
		if got := cleanWithoutRedirectCheck(input, off).Text; !strings.Contains(got, "utm_source=x") {
			t.Errorf("disabled common UTM rule removed from %s: %s", input, got)
		}
	}
	if got := cleanWithoutRedirectCheck("https://instagram.com/p/a/?utm_source=x&keep=1", off).Text; got != "https://instagram.com/p/a/?utm_source=x" {
		t.Errorf("Instagram default remove-unknown should still remove keep: %s", got)
	}
}

func TestLegacyBuiltInUTMKeepMigratesAsLocalException(t *testing.T) {
	settings, err := (Settings{}).WithDefaultService(X, "X", "x.com", "/"+utmRegex+"/")
	if err != nil {
		t.Fatal(err)
	}
	settings, err = settings.WithDefaultServiceParameterRemoved(X, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	legacy := EncodeSettings(settings)
	var legacySettings map[string]json.RawMessage
	if err := json.Unmarshal(legacy, &legacySettings); err != nil {
		t.Fatal(err)
	}
	delete(legacySettings, "commonService")
	legacy, err = json.Marshal(legacySettings)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeSettings(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanWithoutRedirectCheck("https://x.com/?utm_source=1&keep=2", decoded).Text; got != "https://x.com/?utm_source=1&keep=2" {
		t.Fatalf("legacy local UTM keep was not retained: %s", got)
	}
	deleted := decoded.WithoutDefaultService(X)
	if got := cleanWithoutRedirectCheck("https://x.com/?utm_source=1&keep=2", deleted).Text; got != "https://x.com/?keep=2" {
		t.Fatalf("deleted service keep leaked into common behavior: %s", got)
	}
}

func TestCommonServiceRulesRespectLocalOverrides(t *testing.T) {
	settings := Settings{}
	settings, err := settings.WithCommonServiceEditor("utm_source\n/track_[0-9]+/")
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanWithoutRedirectCheck("https://example.test/?utm_source=1&track_42=2&keep=3", settings).Text; got != "https://example.test/?keep=3" {
		t.Fatalf("common rules did not apply globally: %s", got)
	}
	settings, err = settings.WithCommonServiceParameterRemoved(0, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanWithoutRedirectCheck("https://example.test/?utm_source=1&track_42=2", settings).Text; got != "https://example.test/?utm_source=1" {
		t.Fatalf("disabled common exact rule did not remain: %s", got)
	}
	settings, err = settings.WithCommonServiceRemovedUnknown(true)
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanWithoutRedirectCheck("https://youtube.com/watch?v=1&track_42=2", settings).Text; got != "https://youtube.com/watch?v=1" {
		t.Fatalf("common unknown removal removed a protected video ID or kept regex: %s", got)
	}
}

func TestCommonServiceSettingsRoundTrip(t *testing.T) {
	settings, err := (Settings{}).WithCommonServiceEditor("ref:Reference\n/track_[0-9]+/:Tracking")
	if err != nil {
		t.Fatal(err)
	}
	settings, err = settings.WithCommonServiceParameterRemoved(1, false)
	if err != nil {
		t.Fatal(err)
	}
	encoded := EncodeSettings(settings)
	decoded, err := DecodeSettings(encoded)
	if err != nil {
		t.Fatal(err)
	}
	service := decoded.CommonService()
	if got := strings.Join(service.ParameterEntries(), "\n"); got != "ref\n/track_[0-9]+/" {
		t.Fatalf("common entries after round trip = %q", got)
	}
	if decoded.CommonServiceParameterDetail(0) != "Reference" || decoded.CommonServiceParameterDetail(1) != "Tracking" {
		t.Fatal("common parameter descriptions were not retained")
	}
	if service.ParameterRemoved(1) {
		t.Fatal("disabled common entry became enabled after round trip")
	}
}
