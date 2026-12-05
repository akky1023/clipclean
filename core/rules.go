package core

import "regexp"

type Site int

const (
	X Site = iota
	Instagram
	YouTube
	Amazon
	Rakuten
	TikTok
	GoogleMaps
	Facebook
	siteCount
)

type Rule struct {
	ID              string
	Label           string
	RemoveByDefault bool
}

type siteDefinition struct {
	id    string
	label string
	rules []Rule
}

const utmRegex = `(?is:utm_.*)`

var (
	utm    = Rule{"utm_*", "アクセス解析（/" + utmRegex + "/）", true}
	fbclid = Rule{"fbclid", "広告クリックID（fbclid）", true}
	gclid  = Rule{"gclid", "Google 広告クリックID（gclid）", true}
	ttclid = Rule{"ttclid", "TikTok 広告クリックID（ttclid）", true}
	sites  = [siteCount]siteDefinition{
		{"x", "X", []Rule{
			utm, fbclid,
			{"s", "投稿の共有情報（s）", true},
			{"t", "投稿の共有情報（t）", true},
			{"a", "共有リンクのパラメータ（a）", true},
			{"ref_src", "参照元（ref_src）", true},
			{"ref_url", "参照元URL（ref_url）", true},
		}},
		{"instagram", "Instagram", []Rule{
			utm, fbclid,
			{"igsh", "共有情報（igsh）", true},
			{"igshid", "共有情報（igshid）", true},
		}},
		{"youtube", "YouTube", []Rule{
			utm, fbclid,
			{"si", "共有情報（si）", true},
			{"feature", "リンクの作成元（feature）", true},
			{"t", "再生開始時刻（t）", false},
			{"start", "再生開始時刻（start）", false},
			{"time_continue", "再生開始時刻（time_continue）", false},
			{"end", "再生終了時刻（end）", false},
			{"list", "動画のプレイリスト指定（list）", false},
			{"index", "プレイリスト内の位置（index）", false},
		}},
		{"amazon", "Amazon", []Rule{
			utm, fbclid, gclid, ttclid,
			{"ref", "参照元（ref）", true},
			{"ref_", "参照元（ref_）", true},
			{"tag", "アソシエイトID（tag）", false},
			{"linkCode", "アソシエイトリンク種別（linkCode）", false},
			{"ascsubtag", "アソシエイト計測ID（ascsubtag）", false},
		}},
		{"rakuten", "楽天市場", []Rule{
			utm, fbclid, gclid, ttclid,
			{"scid", "参照元（scid）", true},
			{"iasid", "参照元（iasid）", true},
			{"s-id", "参照元（s-id）", true},
		}},
		{"tiktok", "TikTok", []Rule{
			utm, fbclid, gclid, ttclid,
			{"is_from_webapp", "共有元（is_from_webapp）", true},
			{"sender_device", "共有元の端末（sender_device）", true},
			{"share_app_id", "共有元アプリ（share_app_id）", true},
			{"share_link_id", "共有リンクID（share_link_id）", true},
			{"web_id", "Web共有情報（web_id）", true},
			{"_r", "共有情報（_r）", true},
		}},
		{"google_maps", "Google マップ", []Rule{
			utm, fbclid, gclid, ttclid,
			{"entry", "流入元（entry）", true},
			{"g_ep", "共有元情報（g_ep）", true},
			{"g_st", "共有元情報（g_st）", true},
		}},
		{"facebook", "Facebook", []Rule{
			utm, fbclid, gclid, ttclid,
			{"mibextid", "共有情報（mibextid）", true},
			{"rdid", "共有情報（rdid）", true},
			{"extid", "共有情報（extid）", true},
		}},
	}
)

func SiteCount() int         { return len(sites) }
func (s Site) Label() string { return sites[s].label }
func (s Site) Rules() []Rule { return append([]Rule(nil), sites[s].rules...) }

func (r Rule) expression() string {
	if r.ID == utm.ID {
		return utmRegex
	}
	return regexp.QuoteMeta(r.ID)
}

var defaultParameterPatterns = func() [siteCount][]*regexp.Regexp {
	var patterns [siteCount][]*regexp.Regexp
	for i, service := range sites {
		for _, rule := range service.rules {
			patterns[i] = append(patterns[i], regexp.MustCompile("^(?:"+rule.expression()+")$"))
		}
	}
	return patterns
}()

// AllowsRemovingUnknown reports whether s is a built-in service.
func (s Site) AllowsRemovingUnknown() bool {
	return s >= 0 && s < siteCount
}
