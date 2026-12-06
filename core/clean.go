package core

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var (
	link           = regexp.MustCompile(`(?i)https?://[^\s\p{Z}\p{Cc}<>"“”‘’。、，．！？；：「」『』【】（）]+`)
	invalidURIChar = regexp.MustCompile(`[\p{Z}\p{Cc}<>"{}|\\^\x60]`)
)

type Result struct {
	Text      string
	Supported bool
	Changed   bool
}

func isSpace(r rune) bool {
	return unicode.IsSpace(r) && r != '\u0085' || r >= 0x1c && r <= 0x1f
}

func Clean(text string, settings Settings) Result {
	return CleanContext(context.Background(), text, settings)
}

// CleanContext bounds redirect checks for all URLs in a clipboard entry.
func CleanContext(ctx context.Context, text string, settings Settings) Result {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return cleanText(ctx, text, settings, resolveRedirect)
}

type redirectResolver func(context.Context, *url.URL) (*url.URL, error)

func cleanText(ctx context.Context, text string, settings Settings, resolve redirectResolver) Result {
	if !settings.EmbeddedURLs {
		left := strings.TrimLeftFunc(text, isSpace)
		input := strings.TrimRightFunc(left, isSpace)
		cleaned, supported := cleanURL(ctx, input, settings, resolve)
		if !supported || cleaned == input {
			return Result{text, supported, false}
		}
		start := len(text) - len(left)
		return Result{text[:start] + cleaned + left[len(input):], true, true}
	}

	var output strings.Builder
	previous := 0
	supported := false
	for offset := 0; offset < len(text); {
		match := link.FindStringIndex(text[offset:])
		if match == nil {
			break
		}
		start, end := offset+match[0], offset+match[1]
		if start > 0 && isSchemeChar(text[start-1]) {
			offset = start + len("http://")
			continue
		}
		offset = end
		input := trimProsePunctuation(text[start:end])
		cleaned, ok := cleanURL(ctx, input, settings, resolve)
		supported = supported || ok
		if ok && cleaned != input {
			output.WriteString(text[previous:start])
			output.WriteString(cleaned)
			previous = start + len(input)
		}
	}
	if previous == 0 {
		return Result{text, supported, false}
	}
	output.WriteString(text[previous:])
	return Result{output.String(), true, true}
}

func isSchemeChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
		c >= '0' && c <= '9' || strings.ContainsRune("+.-", rune(c))
}

func trimProsePunctuation(text string) string {
	parentheses := strings.Count(text, "(") - strings.Count(text, ")")
	brackets := strings.Count(text, "[") - strings.Count(text, "]")
	braces := strings.Count(text, "{") - strings.Count(text, "}")
	for len(text) > 0 {
		last := text[len(text)-1]
		switch {
		case last == ')' && parentheses < 0:
			parentheses++
		case last == ']' && brackets < 0:
			brackets++
		case last == '}' && braces < 0:
			braces++
		case strings.ContainsRune(".,;:!?'", rune(last)):
		default:
			return text
		}
		text = text[:len(text)-1]
	}
	return text
}

func parseCleanURL(input string) *url.URL {
	if invalidURIChar.MatchString(input) {
		return nil
	}
	uri, err := url.Parse(input)
	if err != nil || uri.Hostname() == "" || uri.User != nil || (uri.Scheme != "http" && uri.Scheme != "https") {
		return nil
	}
	if strings.ContainsAny(uri.Host, "[]") {
		return nil
	}
	if port := uri.Port(); port != "" {
		if _, err := strconv.ParseInt(port, 10, 32); err != nil {
			return nil
		}
	}
	head, fragment, _ := strings.Cut(input, "#")
	if strings.Contains(fragment, "#") || strings.ContainsAny(strings.SplitN(head, "?", 2)[0], "[]") {
		return nil
	}
	// net/url validates percent escapes in the path and fragment only.
	if _, err := url.QueryUnescape(uri.RawQuery); err != nil {
		return nil
	}
	return uri
}

func matchService(input, host, path string, settings Settings) (Site, CustomService, bool) {
	site, matched := settings.defaultSiteFor(host, path, input)
	if site != siteCount {
		return site, CustomService{}, matched
	}
	if custom, matched := settings.customServiceForHost(host, input); matched {
		return siteCount, custom, true
	}
	return settings.serviceForURL(input)
}

func cleanURL(ctx context.Context, input string, settings Settings, resolve redirectResolver) (string, bool) {
	uri := parseCleanURL(input)
	if uri == nil {
		return "", false
	}
	host := strings.ToLower(uri.Hostname())
	site, custom, matchedService := matchService(input, host, uri.Path, settings)
	redirected := false
	if matchedService && (site == siteCount && custom.ChecksFinalURL() ||
		site != siteCount && settings.ChecksDefaultServiceFinalURL(site)) {
		final, err := resolve(ctx, uri)
		if err != nil {
			return input, true
		}
		if destination := final.String(); destination != uri.String() {
			final = parseCleanURL(destination)
			if final == nil {
				return input, true
			}
			input, uri, redirected = destination, final, true
			host = strings.ToLower(uri.Hostname())
			site, custom, matchedService = matchService(input, host, uri.Path, settings)
		}
	}
	// A link shim still needs its destination and signature when used locally.
	if site == Instagram && host == "l.instagram.com" {
		return input, matchedService || redirected
	}
	query := uri.RawQuery
	if query == "" {
		return input, matchedService || redirected
	}

	entries := strings.Split(query, "&")
	kept := entries[:0]
	hasParameter := false
	for _, entry := range entries {
		key, value, _ := strings.Cut(entry, "=")
		name, _ := url.QueryUnescape(key)
		var remove bool
		switch {
		case !matchedService:
			remove = false
		case site == siteCount:
			remove = custom.shouldRemoveParameter(name)
		case settings.defaultService[site] != nil:
			remove = settings.shouldRemoveDefault(site, host, uri.Path, name, value)
		default:
			remove = shouldRemove(site, host, uri.Path, name, value, settings)
		}
		if site != siteCount && defaultProtectedParameter(site, uri.Path, name, value) {
			remove = false
		} else if matchedService && settings.explicitlyKeepsParameter(site, custom, name) && !(site == X && host == "t.co" && (name == "s" || name == "t")) {
			remove = false
		} else if settings.commonServiceOverrides(name) {
			remove = matchedService && remove && explicitlyRemovesParameter(site, custom, name, settings)
		} else {
			remove = remove || settings.commonServiceRemoves(name)
		}
		if !remove {
			kept = append(kept, entry)
			hasParameter = hasParameter || entry != ""
		}
	}
	if len(kept) == len(entries) {
		return input, matchedService || redirected
	}

	head, fragment, hasFragment := strings.Cut(input, "#")
	output := head[:strings.IndexByte(head, '?')]
	if hasParameter {
		output += "?" + strings.Join(kept, "&")
	}
	if hasFragment {
		output += "#" + fragment
	}
	return output, true
}

func shouldRemove(site Site, host, path, name, rawValue string, settings Settings) bool {
	if name == "" {
		return false
	}
	if site == YouTube {
		if name == "v" ||
			name == "list" && (path == "/playlist" || path == "/playlist/" || path == "/embed/videoseries") ||
			name == "search_query" && path == "/results" {
			return false
		}
	}
	if site == X && name == "q" && path == "/search" {
		return false
	}
	if site == Rakuten && name == "scid" {
		value, _ := url.QueryUnescape(rawValue)
		if strings.HasPrefix(value, "af_") {
			return false
		}
	}

	// Short URLs use the UTM rule and the designated share rule.
	shortShareOnly := host == "maps.app.goo.gl" && name != "g_st" ||
		site == TikTok && !strings.HasPrefix(path, "/@") && name != "_r"
	for _, rule := range sites[site].rules {
		if rule.matchesParameter(name) {
			// The shortener may point anywhere. X post metadata applies to X URLs only.
			if host == "t.co" && (name == "s" || name == "t") {
				break
			}
			return (rule.ID == utm.ID || !shortShareOnly) && settings.Removes(site, rule)
		}
	}
	return settings.RemovesUnknown(site)
}

// siteFor identifies built-in hosts even when their specific URL path is unsupported.
// An unrecognized host returns siteCount.
func siteFor(host, path string) (Site, bool) {
	switch host {
	case "x.com", "www.x.com", "mobile.x.com", "twitter.com", "www.twitter.com", "mobile.twitter.com", "t.co":
		return X, true
	case "instagram.com", "www.instagram.com", "m.instagram.com", "l.instagram.com", "instagr.am", "www.instagr.am":
		return Instagram, true
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be":
		return YouTube, true
	case "vm.tiktok.com", "vt.tiktok.com":
		return TikTok, true
	case "maps.app.goo.gl":
		return GoogleMaps, true
	}

	switch strings.TrimPrefix(host, "www.") {
	case "amazon.co.jp", "amazon.com", "amazon.co.uk", "amazon.de", "amazon.fr",
		"amazon.it", "amazon.es", "amazon.ca", "amazon.com.au", "amazon.in",
		"amazon.com.mx", "amazon.com.br", "amazon.nl", "amazon.se", "amazon.pl",
		"amazon.sg", "amazon.ae", "amazon.sa", "amazon.com.tr", "amazon.com.be",
		"amazon.ie", "amazon.eg", "amazon.co.za":
		return Amazon, isAmazonShoppingPage(path)
	case "rakuten.co.jp", "item.rakuten.co.jp", "search.rakuten.co.jp",
		"product.rakuten.co.jp", "ranking.rakuten.co.jp":
		return Rakuten, true
	case "tiktok.com", "m.tiktok.com":
		return TikTok, strings.HasPrefix(path, "/@") || strings.HasPrefix(path, "/t/")
	case "google.com", "google.co.jp", "google.co.uk", "google.de", "google.fr",
		"google.com.au", "google.ca", "google.co.in":
		return GoogleMaps, path == "/maps" || strings.HasPrefix(path, "/maps/")
	case "maps.google.com", "maps.google.co.jp", "maps.google.co.uk", "maps.google.de",
		"maps.google.fr", "maps.google.com.au", "maps.google.ca", "maps.google.co.in":
		return GoogleMaps, path == "" || path == "/" || path == "/maps" || strings.HasPrefix(path, "/maps/")
	case "facebook.com", "m.facebook.com", "mbasic.facebook.com",
		"web.facebook.com", "touch.facebook.com":
		return Facebook, isFacebookContentPage(path)
	}
	return siteCount, false
}

func isAmazonShoppingPage(path string) bool {
	return path == "" || path == "/" || path == "/s" || path == "/s/" ||
		strings.Contains(path, "/dp/") || strings.HasPrefix(path, "/gp/product/") ||
		strings.HasPrefix(path, "/gp/aw/d/") || strings.HasPrefix(path, "/product-reviews/")
}

func isFacebookContentPage(path string) bool {
	switch strings.TrimSuffix(path, "/") {
	case "", "/watch", "/reel", "/photo", "/photo.php", "/photos", "/video.php",
		"/story.php", "/permalink.php", "/profile.php":
		return true
	}
	return strings.HasPrefix(path, "/watch/") || strings.HasPrefix(path, "/reel/") ||
		strings.HasPrefix(path, "/stories/") || strings.HasPrefix(path, "/share/") ||
		strings.HasPrefix(path, "/groups/") || strings.HasPrefix(path, "/marketplace/item/") ||
		strings.Contains(path, "/posts/") || strings.Contains(path, "/videos/") ||
		strings.Contains(path, "/photos/") || strings.Contains(path, "/permalink/")
}
