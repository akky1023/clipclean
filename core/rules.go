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

var utmPattern = regexp.MustCompile("^(?:" + utmRegex + ")$")

var (
	utm    = Rule{"utm_*", "アクセス解析（/" + utmRegex + "/）", true}
	fbclid = Rule{"fbclid", "広告クリックID（fbclid）", true}
	gclid  = Rule{"gclid", "Google 広告クリックID（gclid）", true}
	ttclid = Rule{"ttclid", "TikTok 広告クリックID（ttclid）", true}
	// Keep exact names before regular expressions, as in ParameterEntries.
	sites = [siteCount]siteDefinition{
		{"x", "X", []Rule{
			fbclid,
			{"s", "投稿の共有情報（s）", true},
			{"t", "投稿の共有情報（t）", true},
			{"a", "共有リンクのパラメータ（a）", true},
			{"ref_src", "参照元（ref_src）", true},
			{"ref_url", "参照元URL（ref_url）", true},
			utm,
		}},
		{"instagram", "Instagram", []Rule{
			fbclid,
			{"igsh", "共有情報（igsh）", true},
			{"igshid", "共有情報（igshid）", true},
			{"img_index", "画像の表示位置（img_index）", false},
			{"hl", "表示言語（hl）", false},
			{"next", "遷移先（next）", false},
			utm,
		}},
		{"youtube", "YouTube", []Rule{
			fbclid,
			{"si", "共有情報（si）", true},
			{"feature", "リンクの作成元（feature）", true},
			{"t", "再生開始時刻（t）", false},
			{"start", "再生開始時刻（start）", false},
			{"time_continue", "再生開始時刻（time_continue）", false},
			{"end", "再生終了時刻（end）", false},
			{"list", "動画のプレイリスト指定（list）", false},
			{"index", "プレイリスト内の位置（index）", false},
			utm,
		}},
		{"amazon", "Amazon", []Rule{
			fbclid, gclid, ttclid,
			{"ref", "参照元（ref）", true},
			{"ref_", "参照元（ref_）", true},
			{"tag", "アソシエイトID（tag）", false},
			{"linkCode", "アソシエイトリンク種別（linkCode）", false},
			{"ascsubtag", "アソシエイト計測ID（ascsubtag）", false},
			utm,
		}},
		{"rakuten", "楽天市場", []Rule{
			fbclid, gclid, ttclid,
			{"scid", "参照元（scid）", true},
			{"iasid", "参照元（iasid）", true},
			{"s-id", "参照元（s-id）", true},
			utm,
		}},
		{"tiktok", "TikTok", []Rule{
			fbclid, gclid, ttclid,
			{"is_from_webapp", "共有元（is_from_webapp）", true},
			{"sender_device", "共有元の端末（sender_device）", true},
			{"share_app_id", "共有元アプリ（share_app_id）", true},
			{"share_link_id", "共有リンクID（share_link_id）", true},
			{"web_id", "Web共有情報（web_id）", true},
			{"_r", "共有情報（_r）", true},
			utm,
		}},
		{"google_maps", "Google マップ", []Rule{
			fbclid, gclid, ttclid,
			{"entry", "流入元（entry）", true},
			{"g_ep", "共有元情報（g_ep）", true},
			{"g_st", "共有元情報（g_st）", true},
			utm,
		}},
		{"facebook", "Facebook", []Rule{
			fbclid, gclid, ttclid,
			{"mibextid", "共有情報（mibextid）", true},
			{"rdid", "共有情報（rdid）", true},
			{"extid", "共有情報（extid）", true},
			utm,
		}},
	}
)

func SiteCount() int         { return len(sites) }
func (s Site) Label() string { return sites[s].label }
func (s Site) Rules() []Rule { return append([]Rule(nil), sites[s].rules...) }

func (r Rule) matchesParameter(name string) bool {
	if r.ID == utm.ID {
		return utmPattern.MatchString(name)
	}
	return r.ID == name
}

// AllowsRemovingUnknown reports whether s is a built-in service.
func (s Site) AllowsRemovingUnknown() bool {
	return s >= 0 && s < siteCount
}
