package core

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
)

func cleanWithoutRedirectCheck(text string, settings Settings) Result {
	return cleanText(context.Background(), text, settings, func(_ context.Context, uri *url.URL) (*url.URL, error) {
		return uri, nil
	})
}

func TestCleanChecksRedirectBeforeRemovingParameters(t *testing.T) {
	const input = "https://www.instagram.com/share/reel/abc/?igsh=route"
	const want = "https://www.instagram.com/p/abc/?img_index=2&hl=ja&next=%2Fp%2Fdef%2F"
	checks := 0
	resolve := func(_ context.Context, uri *url.URL) (*url.URL, error) {
		checks++
		if uri.String() != input {
			t.Fatalf("resolver received %q, want %q", uri, input)
		}
		return url.Parse(want + "&igsh=share&unknown=tracking")
	}
	settings, err := (Settings{EmbeddedURLs: true}).WithDefaultServiceFinalURLCheck(Instagram, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanText(t.Context(), "投稿（"+input+"）。", settings, resolve); got != (Result{"投稿（" + want + "）。", true, true}) || checks != 1 {
		t.Fatalf("resolved result = %#v, checks = %d", got, checks)
	}
	if got := cleanText(t.Context(), input, Settings{}, resolve); got != (Result{"https://www.instagram.com/share/reel/abc/", true, true}) || checks != 1 {
		t.Fatalf("disabled result = %#v, checks = %d", got, checks)
	}
	if got := cleanText(t.Context(), input, settings, func(context.Context, *url.URL) (*url.URL, error) {
		return nil, errors.New("redirect check failed")
	}); got != (Result{input, true, false}) {
		t.Fatalf("failed check result = %#v", got)
	}
}

func TestCleanUsesDestinationService(t *testing.T) {
	const input = "https://l.instagram.com/?u=https%3A%2F%2Fyoutube.com%2Fwatch%3Fv%3D1&h=signature"
	const destination = "https://youtube.com/watch?v=1&t=20&si=share&extra=keep"
	settings, err := (Settings{}).WithDefaultServiceFinalURLCheck(Instagram, true)
	if err != nil {
		t.Fatal(err)
	}
	settings, err = settings.WithDefaultServiceFinalURLCheck(X, true)
	if err != nil {
		t.Fatal(err)
	}
	resolve := func(_ context.Context, _ *url.URL) (*url.URL, error) { return url.Parse(destination) }
	if got := cleanText(t.Context(), input, settings, resolve); got != (Result{"https://youtube.com/watch?v=1&t=20&extra=keep", true, true}) {
		t.Fatalf("resolved cross-service result = %#v", got)
	}
	const shortURL = "https://t.co/abc"
	const finalURL = "https://example.org/article"
	if got := cleanText(t.Context(), shortURL, settings, func(context.Context, *url.URL) (*url.URL, error) {
		return url.Parse(finalURL)
	}); got != (Result{finalURL, true, true}) {
		t.Fatalf("resolved short URL without query = %#v", got)
	}

	const unregistered = "https://unregistered.example/?utm_source=x"
	if got := cleanText(t.Context(), unregistered, settings, func(context.Context, *url.URL) (*url.URL, error) {
		t.Fatal("resolver called for an unregistered URL")
		return nil, nil
	}); got != (Result{"https://unregistered.example/", true, true}) {
		t.Fatalf("unregistered result = %#v", got)
	}
}

func TestCleanPreservesURLWhenHTTPSCheckIsUnavailable(t *testing.T) {
	const input = "http://instagram.com/p/abc/?igsh=share&img_index=2"
	settings, err := (Settings{}).WithDefaultServiceFinalURLCheck(Instagram, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := Clean(input, settings); got != (Result{input, true, false}) {
		t.Fatalf("insecure input result = %#v", got)
	}
	if got := Clean(input, Settings{}); got != (Result{"http://instagram.com/p/abc/?img_index=2", true, true}) {
		t.Fatalf("local-only result = %#v", got)
	}
	const relay = "https://l.instagram.com/?u=https%3A%2F%2Fexample.org%2F&h=signature"
	if got := Clean(relay, Settings{}); got != (Result{relay, true, false}) {
		t.Fatalf("local-only relay result = %#v", got)
	}
}

func TestClean(t *testing.T) {
	defaults := Settings{}
	embedded := Settings{EmbeddedURLs: true}
	custom := embedded.WithRemovedUnknown(YouTube, true)
	for _, rule := range YouTube.Rules() {
		if rule.ID == "list" || rule.ID == "t" {
			custom = custom.WithRemoved(YouTube, rule, true)
		}
	}
	for _, rule := range Instagram.Rules() {
		if rule.ID == "igsh" {
			custom = custom.WithRemoved(Instagram, rule, false)
		}
	}
	custom = custom.WithRemovedUnknown(Instagram, false)
	amazonWithoutAffiliate := defaults
	for _, rule := range Amazon.Rules() {
		if !rule.RemoveByDefault {
			amazonWithoutAffiliate = amazonWithoutAffiliate.WithRemoved(Amazon, rule, true)
		}
	}
	cases := []struct {
		settings    Settings
		input, want string
	}{
		{defaults, "http://unregistered.example/utm_source?%55tM_source=x&id=A%20B&id=A+B&utm_campaign=y#utm_medium=z",
			"http://unregistered.example/utm_source?id=A%20B&id=A+B#utm_medium=z"},
		{defaults, "https://unregistered.example/?utm_source=1&utm_source=2&gclid=keep&utm=keep&not_utm_id=keep",
			"https://unregistered.example/?gclid=keep&utm=keep&not_utm_id=keep"},
		{defaults, "https://www.tiktok.com/login?utm_source=tiktok", "https://www.tiktok.com/login"},
		{defaults, "https://www.google.com/search?q=clip&utm_source=x&entry=keep", "https://www.google.com/search?q=clip&entry=keep"},
		{defaults, "https://maps.app.goo.gl/abc?utm_medium=x&g_st=ic", "https://maps.app.goo.gl/abc"},
		{defaults.WithoutDefaultService(X), "https://x.com/?utm_source=x&a=keep", "https://x.com/?a=keep"},
		{defaults.WithRemoved(X, utm, false), "https://x.com/?utm_source=keep&a=share", "https://x.com/?utm_source=keep"},
		{defaults, "https://x.com/u/status/1?s=20&t=abc&a=share", "https://x.com/u/status/1"},
		{defaults, "http://mobile.twitter.com/u/status/1?ref_src=old&a=", "http://mobile.twitter.com/u/status/1"},
		{defaults, "https://t.co/a?utm_source=x&a=share&destination=anything", "https://t.co/a?destination=anything"},
		{defaults, "https://t.co/a?s=link&t=link", "https://t.co/a?s=link&t=link"},
		{defaults, "https://t.co/a", "https://t.co/a"},
		{defaults, "https://www.instagram.com/reel/abc/?igsh=123#fragment", "https://www.instagram.com/reel/abc/#fragment"},
		{defaults, "https://www.instagram.com/share/reel/xyz/?igsh=abc", "https://www.instagram.com/share/reel/xyz/"},
		{defaults, "https://instagr.am/p/abc/?igshid=123", "https://instagr.am/p/abc/"},
		{defaults, "https://youtu.be/abc?si=x&t=45&list=PL1&index=2", "https://youtu.be/abc?t=45&list=PL1&index=2"},
		{defaults, "https://www.youtube.com/watch?v=abc&si=x#t=10", "https://www.youtube.com/watch?v=abc#t=10"},
		{defaults, " https://www.youtube.com/watch?%76=abc&q=A%20B&si=x&q=A+B\t", " https://www.youtube.com/watch?%76=abc&q=A%20B&q=A+B\t"},
		{defaults, "https://www.youtube.com/watch?v=abc&%73i=a&si=b", "https://www.youtube.com/watch?v=abc"},
		{defaults, "https://youtu.be/abc?a=unknown", "https://youtu.be/abc?a=unknown"},
		{defaults, "HTTPS://YouTu.Be:443/あ%2Fabc?&UTM_id=1&v=xyz&&#", "HTTPS://YouTu.Be:443/あ%2Fabc?&v=xyz&&#"},
		{defaults, "https://youtu.be/abc?&si=x&&#", "https://youtu.be/abc#"},
		{embedded, "タイトル（https://youtu.be/abc?si=x&t=3）。\n(https://x.com/u/status/1?s=20), https://example.org/?s=20&utm_medium=x",
			"タイトル（https://youtu.be/abc?t=3）。\n(https://x.com/u/status/1), https://example.org/?s=20"},
		{embedded, "[https://youtu.be/abc?t=1&si=x] とリンク。", "[https://youtu.be/abc?t=1] とリンク。"},
		{embedded, "xhttps://example.org(https://youtu.be/abc?si=x)", "xhttps://example.org(https://youtu.be/abc)"},
		{custom, "https://youtube.com/watch?v=abc&other=1&t=3&list=PL1&si=x", "https://youtube.com/watch?v=abc"},
		{custom, "https://youtube.com/playlist?list=PL1&other=1", "https://youtube.com/playlist?list=PL1"},
		{custom, "https://youtube.com/embed/videoseries?list=PL1&other=1", "https://youtube.com/embed/videoseries?list=PL1"},
		{custom, "https://youtube.com/results?search_query=abc&other=1", "https://youtube.com/results?search_query=abc"},
		{custom, "https://instagram.com/p/abc/?igsh=x&other=1", "https://instagram.com/p/abc/?igsh=x&other=1"},
		{defaults, "https://www.amazon.co.jp/widget/dp/B012345678/ref=abc?ref_=x&tag=example-22&linkCode=osi&th=1&psc=1",
			"https://www.amazon.co.jp/widget/dp/B012345678/ref=abc?tag=example-22&linkCode=osi&th=1&psc=1"},
		{amazonWithoutAffiliate, "https://amazon.com/s?k=clip&rh=n%3A123&tag=example-20&linkCode=osi",
			"https://amazon.com/s?k=clip&rh=n%3A123"},
		{defaults, "https://item.rakuten.co.jp/shop/item/?scid=su_123&iasid=foo&variantId=blue#reviews",
			"https://item.rakuten.co.jp/shop/item/?variantId=blue#reviews"},
		{defaults, "https://search.rakuten.co.jp/search/mall/clip/?s=2&p=3&utm_source=test",
			"https://search.rakuten.co.jp/search/mall/clip/?s=2&p=3"},
		{defaults, "https://item.rakuten.co.jp/shop/item/?scid=af_item_txt&s-id=test",
			"https://item.rakuten.co.jp/shop/item/?scid=af_item_txt"},
		{defaults, "https://www.tiktok.com/@account/video/123?is_from_webapp=1&sender_device=pc&share_app_id=1233&share_link_id=abc",
			"https://www.tiktok.com/@account/video/123"},
		{defaults, "https://www.tiktok.com/@account/photo/123?ttclid=a&lang=ja",
			"https://www.tiktok.com/@account/photo/123?lang=ja"},
		{defaults, "https://vt.tiktok.com/abc/?_t=keep&_r=1", "https://vt.tiktok.com/abc/?_t=keep"},
		{defaults.WithRemovedUnknown(TikTok, true), "https://vt.tiktok.com/abc/?_t=remove&_r=1&utm_source=x",
			"https://vt.tiktok.com/abc/"},
		{defaults, "https://www.tiktok.com/t/abc/?_r=1&token=keep", "https://www.tiktok.com/t/abc/?token=keep"},
		{defaults, "https://www.google.co.jp/maps/dir/?api=1&origin=Tokyo&destination=Kyoto&travelmode=transit&entry=ttu&g_ep=abc&g_st=xyz",
			"https://www.google.co.jp/maps/dir/?api=1&origin=Tokyo&destination=Kyoto&travelmode=transit"},
		{defaults, "https://maps.google.com/?q=A+B&cid=123&gclid=ad", "https://maps.google.com/?q=A+B&cid=123"},
		{defaults, "https://maps.app.goo.gl/abc?g_st=ic&token=keep", "https://maps.app.goo.gl/abc?token=keep"},
		{defaults, "https://m.facebook.com/story.php?story_fbid=123&id=456&mibextid=abc&rdid=xyz",
			"https://m.facebook.com/story.php?story_fbid=123&id=456"},
		{defaults, "https://www.facebook.com/watch/?v=123&fbclid=abc", "https://www.facebook.com/watch/?v=123"},
		{defaults, "https://www.facebook.com/share/r/abc/?mibextid=xyz", "https://www.facebook.com/share/r/abc/"},
		{embedded, "商品: https://www.amazon.co.jp/dp/B012345678?utm_source=a 地図: https://www.google.com/maps?cid=123&entry=ttu",
			"商品: https://www.amazon.co.jp/dp/B012345678 地図: https://www.google.com/maps?cid=123"},
	}

	for _, tc := range cases {
		got := cleanWithoutRedirectCheck(tc.input, tc.settings)
		want := Result{tc.want, true, tc.input != tc.want}
		if got != want {
			t.Errorf("Clean(%q) = %#v, want %#v", tc.input, got, want)
		}
		if cleanWithoutRedirectCheck(got.Text, tc.settings).Changed {
			t.Errorf("cleaning twice changed %q", got.Text)
		}
	}
}

func TestUnsupportedURLs(t *testing.T) {
	for _, input := range []string{
		"文章 https://youtu.be/abc?si=123",
		"https://youtu.be/abc\nhttps://x.com/u/status/1?s=20",
		"https://youtu.be.example/abc?si=123",
		"https://youtu.be@example.com/abc?si=123",
		"https://person@youtu.be/abc?si=123",
		"https://youtu.be/abc?si=%x",
		"https://youtu.be/abc?si=x&v=%x",
		"https://youtu.be/abc?si=x#%",
		"https://[youtu.be]/abc?si=123",
		"https://youtu.be/abc?si=short text",
		"mailto:person@example.com",
		"https://www.amazon.co.jp/ap/signin?ref_=keep",
		"https://amzn.asia/d/example?tag=example-22",
		"https://hb.afl.rakuten.co.jp/hgc/link/?pc=https%3A%2F%2Fitem.rakuten.co.jp&scid=keep",
		"https://example.org/?utm=keep#utm_source=fragment",
		"https://example.org/?utm_source=x&id=%x",
		"https://www.google.com/mapsXYZ?entry=keep",
		"https://www.facebook.com/l.php?u=https%3A%2F%2Fexample.org&fbclid=keep",
		"https://www.facebook.com/dialog/share?href=https%3A%2F%2Fexample.org&mibextid=keep",
		"https://www.facebook.com.example.org/watch?v=123&mibextid=keep",
	} {
		if got := cleanWithoutRedirectCheck(input, Settings{}); got != (Result{Text: input}) {
			t.Errorf("Clean(%q) = %#v, want unsupported", input, got)
		}
	}
	input := "xhttps://youtu.be/abc?si=123"
	if got := cleanWithoutRedirectCheck(input, Settings{EmbeddedURLs: true}); got != (Result{Text: input}) {
		t.Errorf("embedded Clean(%q) = %#v, want unsupported", input, got)
	}
}

func TestSettingsCompatibility(t *testing.T) {
	// A settings file saved before X's "a" rule and the five new services.
	legacy := []byte(`{
	  "version": 1,
	  "embeddedUrls": true,
	  "sites": {
	    "x": { "removeUnknown": false, "remove": { "s": false } },
	    "instagram": { "removeUnknown": true, "remove": { "igsh": false } },
	    "youtube": { "removeUnknown": false, "remove": { "t": true } }
	  }
	}`)
	settings, err := DecodeSettings(legacy)
	if err != nil {
		t.Fatal(err)
	}
	input := "投稿 https://x.com/u/status/1?a=share&s=20"
	if got := cleanWithoutRedirectCheck(input, settings).Text; got != "投稿 https://x.com/u/status/1?s=20" {
		t.Errorf("legacy settings cleaned to %q", got)
	}
	if got := cleanWithoutRedirectCheck("https://www.google.com/maps?cid=123&entry=ttu", settings).Text; got != "https://www.google.com/maps?cid=123" {
		t.Errorf("legacy settings did not get new service defaults: %q", got)
	}

	encoded := EncodeSettings(settings)
	imported, err := DecodeSettings(encoded)
	if err != nil || !bytes.Equal(EncodeSettings(imported), encoded) {
		t.Fatalf("settings round trip: %v", err)
	}
	for _, input := range []string{
		strings.ReplaceAll(string(encoded), `"version": 1`, `"version": 2`),
		strings.ReplaceAll(string(encoded), `"version": 1`, `"version": 1.0`),
		strings.ReplaceAll(string(encoded), `"embeddedUrls": true`, `"embeddedUrls": "true"`),
		strings.ReplaceAll(string(encoded), `"embeddedUrls": true`, `"embeddedUrls": null`),
		string(encoded) + " {}",
		"{ broken",
		"\xff",
		strings.Repeat(" ", MaxSettingsBytes) + string(encoded),
	} {
		if _, err := DecodeSettings([]byte(input)); err == nil {
			t.Error("invalid settings accepted")
		}
	}
}

func TestNewServiceSettings(t *testing.T) {
	var settings Settings
	for _, rule := range Facebook.Rules() {
		if rule.ID == "mibextid" {
			settings = settings.WithRemoved(Facebook, rule, false)
			break
		}
	}
	encoded := EncodeSettings(settings)
	imported, err := DecodeSettings(encoded)
	if err != nil {
		t.Fatal(err)
	}
	input := "https://www.facebook.com/watch?v=123&mibextid=keep&fbclid=remove"
	want := "https://www.facebook.com/watch?v=123&mibextid=keep"
	if got := cleanWithoutRedirectCheck(input, imported); got != (Result{Text: want, Supported: true, Changed: true}) {
		t.Errorf("imported settings cleaned to %#v", got)
	}
}

func TestRemoveUnknownPerBuiltInService(t *testing.T) {
	links := [...]string{
		X:          "https://x.com/user/status/1",
		Instagram:  "https://instagram.com/p/abc/",
		YouTube:    "https://youtu.be/abc",
		Amazon:     "https://amazon.co.jp/dp/B012345678",
		Rakuten:    "https://item.rakuten.co.jp/shop/item/",
		TikTok:     "https://vt.tiktok.com/abc/",
		GoogleMaps: "https://maps.app.goo.gl/abc",
		Facebook:   "https://facebook.com/reel/123",
	}
	for site := range SiteCount() {
		t.Run(Site(site).Label(), func(t *testing.T) {
			settings, err := DecodeSettings(EncodeSettings(Settings{}.WithRemovedUnknown(Instagram, false).WithRemovedUnknown(Site(site), true)))
			if err != nil {
				t.Fatal(err)
			}
			for other, link := range links {
				input := link + "?unknown=1#heading"
				want := Result{input, true, false}
				if other == site {
					want = Result{link + "#heading", true, true}
				}
				if got := cleanWithoutRedirectCheck(input, settings); got != want {
					t.Errorf("Clean(%q) = %+v, want %+v", input, got, want)
				}
			}
		})
	}
	settings := Settings{}.WithRemovedUnknown(Amazon, true)
	if got := cleanWithoutRedirectCheck("https://amazon.com/dp/B012345678?tag=keep&other=remove", settings).Text; got != "https://amazon.com/dp/B012345678?tag=keep" {
		t.Errorf("listed disabled parameter was not kept: %q", got)
	}
}
