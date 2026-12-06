package core

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestDefaultHostsBelongToTheirSites(t *testing.T) {
	for i, hosts := range defaultHosts {
		if len(hosts) == 0 {
			t.Fatalf("site %d has no default hosts", i)
		}
		for _, host := range hosts {
			if got, _ := siteFor(host, ""); got != Site(i) {
				t.Errorf("%s belongs to %d, want %d", host, got, i)
			}
		}
	}
}

func TestRedirectChecksArePerServiceAndDefaultOff(t *testing.T) {
	settings := Settings{}
	for site := range SiteCount() {
		if settings.ChecksDefaultServiceFinalURL(Site(site)) {
			t.Fatalf("built-in redirect check for %s should default to off", Site(site).Label())
		}
	}
	updated, err := settings.WithDefaultServiceFinalURLCheck(Instagram, true)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.ChecksDefaultServiceFinalURL(Instagram) || updated.ChecksDefaultServiceFinalURL(YouTube) || updated.defaultService[Instagram] != nil {
		t.Fatal("changing one redirect check affected another service or created a service overlay")
	}
	updated, err = updated.WithCustomService(-1, "Own", "own.example", "ref")
	if err != nil {
		t.Fatal(err)
	}
	if updated.ChecksCustomServiceFinalURL(0) {
		t.Fatal("custom service redirect check should default to off")
	}
	updated, err = updated.WithCustomServiceFinalURLCheck(0, true)
	if err != nil || !updated.ChecksCustomServiceFinalURL(0) {
		t.Fatalf("custom service redirect check did not turn on: %v", err)
	}
	updated, err = updated.WithCustomService(0, "Renamed", "own.example", "ref")
	if err != nil || !updated.ChecksCustomServiceFinalURL(0) {
		t.Fatalf("editing the custom service lost its opt-in: %v", err)
	}
	encoded := EncodeSettings(updated)
	decoded, err := DecodeSettings(encoded)
	if err != nil || !bytes.Equal(EncodeSettings(decoded), encoded) {
		t.Fatalf("redirect settings round trip failed: %v", err)
	}
	if !decoded.ChecksDefaultServiceFinalURL(Instagram) || decoded.ChecksDefaultServiceFinalURL(YouTube) || !decoded.ChecksCustomServiceFinalURL(0) {
		t.Fatal("redirect check choices changed after import")
	}
	if decoded.ResetDefaultServices().ChecksDefaultServiceFinalURL(Instagram) {
		t.Fatal("reset should restore the built-in redirect check to off")
	}
}

func TestInstagramRemoveUnknownDefaultMigration(t *testing.T) {
	legacy := []byte(`{"version":1,"embeddedUrls":false,"sites":{"x":{"removeUnknown":false,"remove":{}},"instagram":{"removeUnknown":false,"remove":{}},"youtube":{"removeUnknown":false,"remove":{}}}}`)
	settings, err := DecodeSettings(legacy)
	if err != nil || !settings.RemovesUnknown(Instagram) {
		t.Fatalf("legacy Instagram default was not migrated: %v", err)
	}
	encoded := EncodeSettings(settings)
	imported, err := DecodeSettings(encoded)
	if err != nil || !bytes.Equal(EncodeSettings(imported), encoded) || !imported.RemovesUnknown(Instagram) {
		t.Fatalf("migrated Instagram setting did not survive round trip: %v", err)
	}
	explicitlyKept := settings.WithRemovedUnknown(Instagram, false)
	encoded = EncodeSettings(explicitlyKept)
	imported, err = DecodeSettings(encoded)
	if err != nil || !bytes.Equal(EncodeSettings(imported), encoded) || imported.RemovesUnknown(Instagram) {
		t.Fatalf("explicit Instagram choice did not survive round trip: %v", err)
	}
}

func TestLegacyDefaultURLMigration(t *testing.T) {
	const extraPattern = `/^https://video\.example/watch\?/`
	legacy := Settings{custom: []CustomService{{Name: "Own", Host: "own.example", Parameters: []string{"ref"}}}}
	legacy.defaultService[YouTube] = &CustomService{
		Name: "Video", Host: legacyDefaultHostPattern("youtube.com"),
		AdditionalHosts: []string{legacyDefaultHostPattern("www.youtube.com"), extraPattern},
		Parameters:      []string{"si"},
	}
	settings, err := DecodeSettings(EncodeSettings(legacy))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := settings.DefaultService(YouTube).HostList(), []string{"youtube.com", "www.youtube.com", extraPattern}; !slices.Equal(got, want) {
		t.Fatalf("migrated hosts = %q, want %q", got, want)
	}
	migrated := EncodeSettings(settings)
	settings, err = DecodeSettings(migrated)
	if err != nil || !bytes.Equal(EncodeSettings(settings), migrated) {
		t.Fatalf("migrated settings round trip: %v", err)
	}
	for _, test := range []struct{ input, want string }{
		{"https://www.youtube.com/watch?v=1&si=1", "https://www.youtube.com/watch?v=1"},
		{"https://video.example/watch?si=1", "https://video.example/watch"},
		{"https://www.own.example./?ref=1", "https://www.own.example./"},
	} {
		if got := cleanWithoutRedirectCheck(test.input, settings).Text; got != test.want {
			t.Errorf("Clean(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestEditedDefaultWildcard(t *testing.T) {
	settings, err := (Settings{}).WithDefaultService(Amazon, "Amazon", "*.amazon.co.jp", "ref")
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanWithoutRedirectCheck("https://shop.a.amazon.co.jp/dp/123?ref=1", settings).Text; got != "https://shop.a.amazon.co.jp/dp/123" {
		t.Errorf("subdomain was not cleaned: %s", got)
	}
	if cleanWithoutRedirectCheck("https://www.amazon.co.jp/ap/signin?ref=1", settings).Supported {
		t.Fatal("reserved host lost its path restriction")
	}
}

func TestLegacyDefaultParameterExpressions(t *testing.T) {
	legacy := Settings{}
	legacy.defaultService[YouTube] = &CustomService{
		Name:                   "Video",
		Host:                   "youtube.com",
		ParameterRegex:         []string{utmRegex, "si", "t", "campaign_[0-9]+"},
		DisabledParameterRegex: []string{"t"},
	}
	settings, err := DecodeSettings(EncodeSettings(legacy))
	if err != nil {
		t.Fatal(err)
	}
	service := settings.DefaultService(YouTube)
	want := []string{"si", "t", "/" + utmRegex + "/", "/campaign_[0-9]+/"}
	if got := service.ParameterEntries(); !slices.Equal(got, want) || service.ParameterRemoved(1) {
		t.Fatalf("migrated entries = %q with t enabled=%t", got, service.ParameterRemoved(1))
	}
	settings, err = settings.WithDefaultService(YouTube, service.Name, service.Host, strings.Join(want, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	encoded := EncodeSettings(settings)
	settings, err = DecodeSettings(encoded)
	if err != nil || !bytes.Equal(EncodeSettings(settings), encoded) {
		t.Fatalf("migrated settings round trip: %v", err)
	}
	input := "https://youtube.com/watch?v=1&si=1&t=20&UTM_SOURCE=1&campaign_2=1&si_extra=1"
	if got := cleanWithoutRedirectCheck(input, settings).Text; got != "https://youtube.com/watch?v=1&t=20&si_extra=1" {
		t.Errorf("unexpected result after migration: %s", got)
	}
}

func TestDefaultServiceEditDeleteAndReset(t *testing.T) {
	const timeIndex, shareIndex = 3, 1
	initial := Settings{EmbeddedURLs: true}
	var err error
	initial, err = initial.WithCustomService(-1, "Own", "own.example", "ref")
	if err != nil {
		t.Fatal(err)
	}
	initial = initial.WithRemoved(YouTube, sites[YouTube].rules[timeIndex], true)
	initial = initial.WithRemoved(X, sites[X].rules[shareIndex], false)
	legacy := EncodeSettings(initial)
	decoded, err := DecodeSettings(legacy)
	if err != nil || !bytes.Equal(EncodeSettings(decoded), legacy) {
		t.Fatalf("old JSON changed after import: %v", err)
	}
	if !decoded.HasDefaultService(YouTube) || decoded.DefaultService(YouTube).Name != "YouTube" {
		t.Fatal("default service is missing")
	}
	if !decoded.DefaultService(YouTube).ParameterRemoved(timeIndex) {
		t.Fatal("old chip choice was not retained")
	}
	if got := decoded.DefaultServiceParameterDetail(YouTube, timeIndex); got != sites[YouTube].rules[timeIndex].Label {
		t.Fatalf("unexpected detail: %q", got)
	}
	edited, err := decoded.WithDefaultService(YouTube, "Video", "youtube.com\nexample.video", "si t\n/custom_.*/\n/track_[0-9]+/")
	if err != nil {
		t.Fatal(err)
	}
	if edited.DefaultService(YouTube).Name != "Video" || edited.DefaultServiceParameterDetail(YouTube, 2) != "" || edited.DefaultServiceParameterDetail(YouTube, 4) != "" {
		t.Fatal("edited default service name or details are wrong")
	}
	if !edited.DefaultService(YouTube).ParameterRemoved(1) {
		t.Fatal("retained chip choice was lost during edit")
	}
	for _, test := range []struct {
		input, want string
		supported   bool
	}{
		{"https://youtube.com/watch?v=abc&si=1&t=2&feature=3", "https://youtube.com/watch?v=abc&feature=3", true},
		{"https://youtu.be/abc?si=1", "https://youtu.be/abc?si=1", false},
		{"https://example.video/watch?v=abc&si=1&custom_id=2&track_12=3", "https://example.video/watch?v=abc", true},
		{"https://own.example/?ref=1", "https://own.example/", true},
	} {
		got := cleanWithoutRedirectCheck(test.input, edited)
		if got.Text != test.want || got.Supported != test.supported {
			t.Errorf("Clean(%q) = %+v, want %q supported=%t", test.input, got, test.want, test.supported)
		}
	}
	edited, err = edited.WithDefaultServiceRemovedUnknown(YouTube, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ input, want string }{
		{"https://youtube.com/watch?v=abc&other=1", "https://youtube.com/watch?v=abc"},
		{"https://youtube.com/playlist?list=PL1&other=1", "https://youtube.com/playlist?list=PL1"},
		{"https://youtube.com/results?search_query=go&other=1", "https://youtube.com/results?search_query=go"},
	} {
		if got := cleanWithoutRedirectCheck(test.input, edited).Text; got != test.want {
			t.Errorf("safeguard: got %q, want %q", got, test.want)
		}
	}
	snapshot := EncodeSettings(edited)
	imported, err := DecodeSettings(snapshot)
	if err != nil || !bytes.Equal(EncodeSettings(imported), snapshot) {
		t.Fatalf("edited service did not survive JSON round trip: %v", err)
	}
	if got := imported.DefaultService(YouTube).Name; got != "Video" {
		t.Fatalf("lost name after import: %s", got)
	}
	deleted := imported.WithoutDefaultService(YouTube)
	if deleted.HasDefaultService(YouTube) || cleanWithoutRedirectCheck("https://youtube.com/watch?v=abc&si=1", deleted).Supported {
		t.Fatal("deleted default remains active")
	}
	deleted, err = DecodeSettings(EncodeSettings(deleted))
	if err != nil || deleted.HasDefaultService(YouTube) {
		t.Fatalf("deletion marker did not survive JSON: %v", err)
	}
	reset := deleted.ResetDefaultServices()
	if !reset.HasDefaultService(YouTube) || reset.DefaultService(YouTube).Name != "YouTube" || reset.DefaultService(YouTube).ParameterRemoved(timeIndex) || !reset.DefaultService(X).ParameterRemoved(shareIndex) {
		t.Fatal("defaults and chip choices were not restored")
	}
	if !reset.EmbeddedURLs || reset.CustomServiceCount() != 1 || reset.CustomService(0).Name != "Own" {
		t.Fatal("reset modified unrelated settings")
	}
	if got := cleanWithoutRedirectCheck("https://youtu.be/abc?si=1", reset).Text; got != "https://youtu.be/abc" {
		t.Fatalf("restored service did not clean: %s", got)
	}
}

func TestFreshDefaultServicePatternsRoundTrip(t *testing.T) {
	cleanCases := []struct {
		site        Site
		input, want string
	}{
		{X, "HTTPS://WWW.X.COM:443/u/status/1?UTM_SOURCE=x&a=share&q=keep", "HTTPS://WWW.X.COM:443/u/status/1?q=keep"},
		{Instagram, "https://instagram.com/p/abc/?utm_source=x&igsh=share&img_index=2&hl=ja&next=%2Ffoo&id=remove", "https://instagram.com/p/abc/?img_index=2&hl=ja&next=%2Ffoo"},
		{YouTube, "https://youtube.com/watch?v=abc&si=share&t=45", "https://youtube.com/watch?v=abc&t=45"},
		{Amazon, "https://amazon.co.jp/dp/B012345678?ref_=campaign&tag=affiliate-22&th=1", "https://amazon.co.jp/dp/B012345678?tag=affiliate-22&th=1"},
		{Rakuten, "https://item.rakuten.co.jp/shop/item/?scid=campaign&variantId=blue", "https://item.rakuten.co.jp/shop/item/?variantId=blue"},
		{TikTok, "https://www.tiktok.com/@account/video/123?is_from_webapp=1&lang=ja", "https://www.tiktok.com/@account/video/123?lang=ja"},
		{GoogleMaps, "https://www.google.com/maps/dir/?api=1&origin=Tokyo&entry=ttu", "https://www.google.com/maps/dir/?api=1&origin=Tokyo"},
		{Facebook, "https://www.facebook.com/watch/?v=123&mibextid=share", "https://www.facebook.com/watch/?v=123"},
	}
	unsupportedPaths := []struct {
		site  Site
		input string
	}{
		{GoogleMaps, "https://www.google.com/search?q=clip&entry=ttu"},
		{Amazon, "https://www.amazon.co.jp/ap/signin?ref_=campaign"},
		{TikTok, "https://www.tiktok.com/login?_r=share"},
		{Facebook, "https://www.facebook.com/l.php?fbclid=share"},
	}

	initial := Settings{}
	for siteIndex := range SiteCount() {
		site := Site(siteIndex)
		fresh := initial.DefaultService(site)
		wantHosts := defaultHosts[site]
		if got := fresh.HostList(); !slices.Equal(got, wantHosts) {
			t.Errorf("%s default URL entries = %q, want %q", sites[site].label, got, wantHosts)
		}

		entries := fresh.ParameterEntries()
		if len(entries) != len(sites[site].rules)-1 {
			t.Fatalf("%s has %d displayed parameter entries, want %d", sites[site].label, len(entries), len(sites[site].rules))
		}
		entryIndex := 0
		for _, rule := range sites[site].rules {
			if rule.ID == utm.ID {
				continue
			}
			entry := entries[entryIndex]
			if entry != rule.ID || initial.DefaultServiceParameterDetail(site, entryIndex) != rule.Label {
				t.Errorf("%s parameter entry %d = %q, want %q and its rule description", sites[site].label, entryIndex, entry, rule.ID)
			}
			if fresh.ParameterRemoved(entryIndex) != rule.RemoveByDefault {
				t.Errorf("%s parameter entry %d changed its enabled state", sites[site].label, entryIndex)
			}
			entryIndex++
		}

		edited, err := initial.WithDefaultService(site, fresh.Name,
			strings.Join(fresh.HostList(), "\n"), strings.Join(entries, "\n"))
		if err != nil {
			t.Fatalf("%s fresh default edit failed: %v", sites[site].label, err)
		}
		encoded := EncodeSettings(edited)
		imported, err := DecodeSettings(encoded)
		if err != nil || !bytes.Equal(EncodeSettings(imported), encoded) {
			t.Fatalf("%s fresh default round trip failed: %v", sites[site].label, err)
		}
		service := imported.DefaultService(site)
		if !slices.Equal(service.HostList(), fresh.HostList()) || !slices.Equal(service.ParameterEntries(), entries) {
			t.Errorf("%s displayed entries changed after round trip", sites[site].label)
		}
		for _, rule := range sites[site].rules {
			if rule.ID == utm.ID {
				continue
			}
			index := slices.Index(service.ParameterEntries(), rule.ID)
			if service.ParameterRemoved(index) != rule.RemoveByDefault {
				t.Errorf("%s parameter %q changed its enabled state after round trip", sites[site].label, rule.ID)
			}
			wantRemoved := rule.RemoveByDefault
			if rule.ID == utm.ID {
				wantRemoved = false
			}
			if imported.Removes(site, rule) != wantRemoved {
				t.Errorf("%s settings ID %q changed its default state", sites[site].label, rule.ID)
			}
		}
		for _, test := range cleanCases {
			if test.site != site {
				continue
			}
			want := Result{Text: test.want, Supported: true, Changed: test.input != test.want}
			before, after := cleanWithoutRedirectCheck(test.input, initial), cleanWithoutRedirectCheck(test.input, imported)
			if before != want || after != want {
				t.Errorf("%s Clean(%q) before = %+v, after = %+v, want %+v", sites[site].label, test.input, before, after, want)
			}
		}
		for _, test := range unsupportedPaths {
			if test.site != site {
				continue
			}
			want := Result{Text: test.input}
			before, after := cleanWithoutRedirectCheck(test.input, initial), cleanWithoutRedirectCheck(test.input, imported)
			if before != want || after != want {
				t.Errorf("%s Clean(%q) before = %+v, after = %+v, want %+v", sites[site].label, test.input, before, after, want)
			}
		}
	}
}

func TestDefaultServiceHostConflictsAndPristineToggles(t *testing.T) {
	settings := Settings{}
	var err error
	settings, err = settings.WithDefaultServiceParameterRemoved(X, 1, false)
	if err != nil || settings.Removes(X, sites[X].rules[1]) || settings.defaultService[X] != nil {
		t.Fatalf("pristine chip toggle created an overlay: %v", err)
	}
	settings, err = settings.WithDefaultServiceRemovedUnknown(X, true)
	if err != nil || !settings.RemovesUnknown(X) || settings.defaultService[X] != nil {
		t.Fatalf("pristine unknown toggle created an overlay: %v", err)
	}
	if _, err := settings.WithDefaultService(X, "X", "youtube.com", "s"); err == nil {
		t.Fatal("accepted a host belonging to another built-in service")
	}
	settings, err = settings.WithCustomService(-1, "Own", "own.example", "ref")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.WithDefaultService(X, "X", "own.example", "s"); err == nil {
		t.Fatal("accepted an existing custom host")
	}
	settings, err = settings.WithDefaultService(X, "X", "x.com\nreserved.example", "s")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.WithCustomService(-1, "Own 2", "reserved.example", "ref"); err == nil {
		t.Fatal("accepted an edited default host as a custom host")
	}
	if _, err := settings.WithDefaultService(Instagram, "Instagram", "reserved.example", "igsh"); err == nil {
		t.Fatal("accepted another edited default host")
	}
	deleted := settings.WithoutDefaultService(X)
	if _, err := deleted.WithCustomService(-1, "Own 2", "x.com", "ref"); err == nil {
		t.Fatal("accepted a reserved built-in host after deletion")
	}
	malformed := bytes.Replace(EncodeSettings(settings), []byte(`"service": {`), []byte(`"deleted": true, "service": {`), 1)
	if _, err := DecodeSettings(malformed); err == nil {
		t.Fatal("accepted simultaneous deletion and overlay")
	}
}

func TestEditedDefaultHostAliasesStayExact(t *testing.T) {
	initial := Settings{}
	service := initial.DefaultService(X)
	renamed, err := initial.WithDefaultService(X, "Renamed", strings.Join(service.HostList(), "\n"), strings.Join(service.ParameterEntries(), "\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		host      string
		supported bool
	}{
		{"x.com", true}, {"www.x.com", true}, {"t.co", true},
		{"www.t.co", false}, {"x.com.", false},
	} {
		if got := cleanWithoutRedirectCheck("https://"+test.host+"/u?a=1", renamed).Supported; got != test.supported {
			t.Errorf("renamed %s supported=%t, want %t", test.host, got, test.supported)
		}
	}
	listed := slices.DeleteFunc(service.HostList(), func(host string) bool { return host == "www.x.com" })
	edited, err := renamed.WithDefaultService(X, "Renamed", strings.Join(listed, "\n"), strings.Join(service.ParameterEntries(), "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cleanWithoutRedirectCheck("https://www.x.com/u?a=1", edited).Supported || !cleanWithoutRedirectCheck("https://x.com/u?a=1", edited).Supported {
		t.Fatal("removing one displayed alias did not remove just that alias")
	}
	unknown, err := renamed.WithDefaultServiceRemovedUnknown(X, true)
	if err != nil {
		t.Fatal(err)
	}
	unknown, err = unknown.WithDefaultServiceParameterRemoved(X, slices.Index(unknown.DefaultService(X).ParameterEntries(), "s"), false)
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanWithoutRedirectCheck("https://t.co/abc?s=1", unknown).Text; got != "https://t.co/abc" {
		t.Fatalf("t.co special case changed after rename: %s", got)
	}
}

func TestNewTikTokHostIsNotAShortURL(t *testing.T) {
	settings, err := (Settings{}).WithDefaultService(TikTok, "TikTok", "tiktok.com\nnew.example", "is_from_webapp")
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanWithoutRedirectCheck("https://new.example/share?is_from_webapp=1", settings).Text; got != "https://new.example/share" {
		t.Fatalf("new host inherited short URL restriction: %s", got)
	}
	if cleanWithoutRedirectCheck("https://tiktok.com/share?is_from_webapp=1", settings).Supported {
		t.Fatal("original TikTok host lost its path gate")
	}
}
