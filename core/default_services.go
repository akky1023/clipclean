package core

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// The default URL patterns retain the individual aliases recognized by siteFor.
var defaultHostBases = [siteCount][]string{
	X:          {"x.com", "www.x.com", "mobile.x.com", "twitter.com", "www.twitter.com", "mobile.twitter.com", "t.co"},
	Instagram:  {"instagram.com", "www.instagram.com", "m.instagram.com", "instagr.am", "www.instagr.am", "l.instagram.com"},
	YouTube:    {"youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be"},
	Amazon:     {"amazon.co.jp", "amazon.com", "amazon.co.uk", "amazon.de", "amazon.fr", "amazon.it", "amazon.es", "amazon.ca", "amazon.com.au", "amazon.in", "amazon.com.mx", "amazon.com.br", "amazon.nl", "amazon.se", "amazon.pl", "amazon.sg", "amazon.ae", "amazon.sa", "amazon.com.tr", "amazon.com.be", "amazon.ie", "amazon.eg", "amazon.co.za"},
	Rakuten:    {"rakuten.co.jp", "item.rakuten.co.jp", "search.rakuten.co.jp", "product.rakuten.co.jp", "ranking.rakuten.co.jp"},
	TikTok:     {"vm.tiktok.com", "vt.tiktok.com", "tiktok.com", "m.tiktok.com"},
	GoogleMaps: {"maps.app.goo.gl", "google.com", "google.co.jp", "google.co.uk", "google.de", "google.fr", "google.com.au", "google.ca", "google.co.in", "maps.google.com", "maps.google.co.jp", "maps.google.co.uk", "maps.google.de", "maps.google.fr", "maps.google.com.au", "maps.google.ca", "maps.google.co.in"},
	Facebook:   {"facebook.com", "m.facebook.com", "mbasic.facebook.com", "web.facebook.com", "touch.facebook.com"},
}

var defaultHosts = buildDefaultHosts()

var defaultURLPatterns = func() [siteCount]CustomService {
	var defaults [siteCount]CustomService
	for i, hosts := range defaultHosts {
		defaults[i] = CustomService{Host: hosts[0], AdditionalHosts: hosts[1:], ExactHosts: true}
		for _, host := range hosts {
			defaults[i].domainRegex = append(defaults[i].domainRegex, compileDomainPattern(host))
		}
	}
	return defaults
}()

func legacyDefaultHostPattern(host string) string {
	return `/(?i:^https?://` + regexp.QuoteMeta(host) + `)(?::[0-9]*)?(?:[/?#]|$)/`
}

// DefaultHostLabel returns the hostname for an exact built-in URL pattern.
func DefaultHostLabel(site Site, entry string) string {
	if validDefaultSite(site) {
		for _, host := range defaultHosts[site] {
			if entry == legacyDefaultHostPattern(host) {
				return host
			}
		}
	}
	return entry
}

func buildDefaultHosts() [siteCount][]string {
	var hosts [siteCount][]string
	for i, bases := range defaultHostBases {
		for _, host := range bases {
			if !slices.Contains(hosts[i], host) {
				hosts[i] = append(hosts[i], host)
			}
			alias := "www." + host
			if owner, _ := siteFor(alias, ""); owner == Site(i) && !slices.Contains(hosts[i], alias) {
				hosts[i] = append(hosts[i], alias)
			}
		}
	}
	return hosts
}

func validDefaultSite(site Site) bool { return site >= 0 && site < siteCount }

func (s Settings) HasDefaultService(site Site) bool {
	return validDefaultSite(site) && !s.defaultDeleted[site]
}

// DefaultService returns the editable representation of a built-in service.
func (s Settings) DefaultService(site Site) CustomService {
	if !validDefaultSite(site) {
		return CustomService{}
	}
	if overlay := s.defaultService[site]; overlay != nil {
		service := cloneCustomService(*overlay)
		service.CheckFinalURL = boolPointer(s.ChecksDefaultServiceFinalURL(site))
		return service
	}
	service := cloneCustomService(defaultURLPatterns[site])
	service.Name = sites[site].label
	service.RemoveUnknown = s.RemovesUnknown(site)
	service.CheckFinalURL = boolPointer(s.ChecksDefaultServiceFinalURL(site))
	for _, rule := range sites[site].rules {
		if rule.ID == utm.ID {
			if value, configured := s.remove[site][rule.ID]; configured {
				service.ParameterRegex = append(service.ParameterRegex, utmRegex)
				service.regex = append(service.regex, utmPattern)
				if !value {
					service.DisabledParameterRegex = append(service.DisabledParameterRegex, utmRegex)
				}
			}
			continue
		}
		service.Parameters = append(service.Parameters, rule.ID)
		if !s.Removes(site, rule) {
			service.DisabledParameters = append(service.DisabledParameters, rule.ID)
		}
	}
	return service
}

func (s Settings) ChecksDefaultServiceFinalURL(site Site) bool {
	if !s.HasDefaultService(site) {
		return false
	}
	configured := s.checkDefaultFinalURL[site]
	return configured != nil && *configured
}

func (s Settings) WithDefaultServiceFinalURLCheck(site Site, enabled bool) (Settings, error) {
	if !s.HasDefaultService(site) {
		return s, errors.New("サービスが見つかりません")
	}
	next := s
	next.checkDefaultFinalURL[site] = boolPointer(enabled)
	if err := next.checkSettingsSize(); err != nil {
		return s, err
	}
	return next, nil
}

func (s Settings) DefaultServiceParameterDetail(site Site, parameterIndex int) string {
	if !validDefaultSite(site) || parameterIndex < 0 {
		return ""
	}
	overlay := s.defaultService[site]
	if overlay == nil {
		for _, rule := range sites[site].rules {
			if rule.ID == utm.ID {
				if _, configured := s.remove[site][rule.ID]; configured && parameterIndex == 0 {
					return rule.Label
				}
				continue
			}
			if parameterIndex == 0 {
				return rule.Label
			}
			parameterIndex--
		}
		return ""
	}
	entries := overlay.ParameterEntries()
	if parameterIndex >= len(entries) {
		return ""
	}
	entry := entries[parameterIndex]
	if description, exists := overlay.ParameterDescriptions[entry]; exists {
		return description
	}
	return defaultParameterDescription(site, entry)
}

func defaultParameterDescription(site Site, entry string) string {
	for _, rule := range sites[site].rules {
		name := rule.ID
		if rule.ID == utm.ID {
			name = "/" + utmRegex + "/"
		}
		if name == entry {
			return rule.Label
		}
	}
	return ""
}

// WithDefaultService replaces the editable fields, retaining chip choices for
// entries whose names remain in the new list.
func (s Settings) WithDefaultService(site Site, name, hosts, parameters string) (Settings, error) {
	return s.withDefaultService(site, name, hosts, parameters, false)
}

// WithDefaultServiceEditor saves parameter entries with optional descriptions.
func (s Settings) WithDefaultServiceEditor(site Site, name, hosts, parameters string) (Settings, error) {
	return s.withDefaultService(site, name, hosts, parameters, true)
}

func (s Settings) withDefaultService(site Site, name, hosts, parameters string, editDescriptions bool) (Settings, error) {
	if !s.HasDefaultService(site) {
		return s, errors.New("サービスが見つかりません")
	}
	if len(name)+len(hosts)+len(parameters) > MaxSettingsBytes {
		return s, errors.New("設定ファイルが大きすぎます")
	}
	service, err := parseService(name, hosts, parameters, site, editDescriptions)
	if err != nil {
		return s, err
	}
	previous := s.DefaultService(site)
	if editDescriptions {
		for _, entry := range service.ParameterEntries() {
			if _, exists := service.ParameterDescriptions[entry]; !exists && defaultParameterDescription(site, entry) != "" {
				service.setParameterDescription(entry, "")
			}
		}
	} else {
		service.copyParameterDescriptions(previous)
	}
	service.RemoveUnknown = previous.RemoveUnknown
	for _, parameter := range service.Parameters {
		if slices.Contains(previous.DisabledParameters, parameter) ||
			slices.Contains(previous.DisabledParameterRegex, regexp.QuoteMeta(parameter)) {
			service.DisabledParameters = append(service.DisabledParameters, parameter)
		}
	}
	for _, expression := range service.ParameterRegex {
		if slices.Contains(previous.DisabledParameterRegex, expression) ||
			slices.ContainsFunc(previous.DisabledParameters, func(parameter string) bool {
				return regexp.QuoteMeta(parameter) == expression
			}) {
			service.DisabledParameterRegex = append(service.DisabledParameterRegex, expression)
		}
	}
	if err := s.validateDefaultHosts(site, service); err != nil {
		return s, err
	}
	next := s
	next.defaultService[site] = &service
	if err := next.checkSettingsSize(); err != nil {
		return s, err
	}
	return next, nil
}

func (s Settings) validateDefaultHosts(site Site, service CustomService) error {
	registered := make(map[string]bool)
	for _, other := range s.custom {
		for _, host := range other.HostList() {
			registered[customHostKey(host)] = true
		}
	}
	for otherSite, other := range s.defaultService {
		if Site(otherSite) == site || other == nil || s.defaultDeleted[otherSite] {
			continue
		}
		for _, host := range other.HostList() {
			registered[customHostKey(host)] = true
		}
	}
	for _, host := range service.HostList() {
		if registered[customHostKey(host)] {
			return fmt.Errorf("別のサービスに登録済みのホストです（%s）", host)
		}
	}
	return nil
}

func (s Settings) WithoutDefaultService(site Site) Settings {
	if validDefaultSite(site) {
		s.defaultDeleted[site] = true
		s.defaultService[site] = nil
	}
	return s
}

func (s Settings) WithDefaultServiceParameterRemoved(site Site, parameterIndex int, enabled bool) (Settings, error) {
	if !s.HasDefaultService(site) {
		return s, errors.New("サービスが見つかりません")
	}
	if s.defaultService[site] == nil {
		if parameterIndex < 0 || parameterIndex >= len(sites[site].rules) {
			return s, errors.New("パラメータが見つかりません")
		}
		next := s.WithRemoved(site, sites[site].rules[parameterIndex], enabled)
		if err := next.checkSettingsSize(); err != nil {
			return s, err
		}
		return next, nil
	}
	service := s.DefaultService(site)
	if parameterIndex < 0 || parameterIndex >= len(service.Parameters)+len(service.ParameterRegex) {
		return s, errors.New("パラメータが見つかりません")
	}
	if parameterIndex < len(service.Parameters) {
		name := service.Parameters[parameterIndex]
		service.DisabledParameters = setDisabled(service.DisabledParameters, name, !enabled)
	} else {
		expression := service.ParameterRegex[parameterIndex-len(service.Parameters)]
		service.DisabledParameterRegex = setDisabled(service.DisabledParameterRegex, expression, !enabled)
	}
	next := s
	next.defaultService[site] = &service
	if err := next.checkSettingsSize(); err != nil {
		return s, err
	}
	return next, nil
}

func (s Settings) WithDefaultServiceRemovedUnknown(site Site, enabled bool) (Settings, error) {
	if !s.HasDefaultService(site) {
		return s, errors.New("サービスが見つかりません")
	}
	if s.defaultService[site] == nil {
		next := s.WithRemovedUnknown(site, enabled)
		if err := next.checkSettingsSize(); err != nil {
			return s, err
		}
		return next, nil
	}
	service := s.DefaultService(site)
	service.RemoveUnknown = enabled
	next := s
	next.defaultService[site] = &service
	if err := next.checkSettingsSize(); err != nil {
		return s, err
	}
	return next, nil
}

// ResetDefaultServices restores all built-in services and their chip choices.
// Custom services and unrelated settings are retained.
func (s Settings) ResetDefaultServices() Settings {
	s.defaultDeleted = [siteCount]bool{}
	s.defaultService = [siteCount]*CustomService{}
	s.checkDefaultFinalURL = [siteCount]*bool{}
	s.remove = [siteCount]map[string]bool{}
	s.removeUnknown = [siteCount]bool{}
	s.removeUnknownSet = [siteCount]bool{}
	return s
}

func cloneCustomService(service CustomService) CustomService {
	if service.CheckFinalURL != nil {
		check := *service.CheckFinalURL
		service.CheckFinalURL = &check
	}
	service.AdditionalHosts = slices.Clone(service.AdditionalHosts)
	service.Parameters = slices.Clone(service.Parameters)
	service.ParameterRegex = slices.Clone(service.ParameterRegex)
	service.ParameterDescriptions = maps.Clone(service.ParameterDescriptions)
	service.DisabledParameters = slices.Clone(service.DisabledParameters)
	service.DisabledParameterRegex = slices.Clone(service.DisabledParameterRegex)
	return service
}

func (s Settings) defaultSiteFor(host, path, input string) (Site, bool) {
	if host == "l.instagram.com" {
		for _, service := range s.custom {
			if slices.Contains(service.HostList(), host) && service.matchesDomain(input) {
				return siteCount, false
			}
		}
		for index, service := range s.defaultService {
			if service != nil && !s.defaultDeleted[index] && slices.Contains(service.HostList(), host) && service.matchesDomain(input) {
				return Site(index), true
			}
		}
	}
	site, pathOK := siteFor(host, path)
	if validDefaultSite(site) {
		if s.defaultDeleted[site] {
			return site, false
		}
		if overlay := s.defaultService[site]; overlay != nil {
			return site, pathOK && (overlay.matchesDomain(input) || overlay.matchesURL(input))
		}
		return site, pathOK && defaultURLPatterns[site].matchesDomain(input)
	}
	for i, overlay := range s.defaultService {
		if overlay != nil && !s.defaultDeleted[i] && (overlay.matchesDomain(input) || !overlay.ExactHosts && overlay.matchesLegacyAlias(host, true)) {
			return Site(i), true
		}
	}
	return siteCount, false
}

func builtInHost(host string) bool {
	owner, _ := siteFor(strings.TrimSuffix(host, "."), "")
	return owner != siteCount
}

func (s Settings) shouldRemoveDefault(site Site, host, path, name, rawValue string) bool {
	if defaultProtectedParameter(site, path, name, rawValue) {
		return false
	}
	service := *s.defaultService[site]
	shortShareOnly := host == "maps.app.goo.gl" && name != "g_st" ||
		site == TikTok && builtInHost(host) && !strings.HasPrefix(path, "/@") && name != "_r"
	if host == "t.co" && (name == "s" || name == "t") {
		return service.RemoveUnknown
	}
	if service.matchesParameterWithState(name, true) {
		return false
	}
	if service.matchesParameterWithState(name, false) {
		return !shortShareOnly
	}
	return name != "" && service.RemoveUnknown
}

func defaultProtectedParameter(site Site, path, name, rawValue string) bool {
	if name == "" {
		return true
	}
	if site == YouTube && (name == "v" ||
		name == "list" && (path == "/playlist" || path == "/playlist/" || path == "/embed/videoseries") ||
		name == "search_query" && path == "/results") {
		return true
	}
	if site == X && name == "q" && path == "/search" {
		return true
	}
	if site == Rakuten && name == "scid" {
		value, _ := url.QueryUnescape(rawValue)
		return strings.HasPrefix(value, "af_")
	}
	return false
}

func (s Settings) validateDefaultState() error {
	for i, service := range s.defaultService {
		if service == nil {
			continue
		}
		if s.defaultDeleted[i] {
			return fmt.Errorf("削除済みのサービスに編集内容があります（%s）", sites[i].id)
		}
		if err := s.validateDefaultHosts(Site(i), *service); err != nil {
			return err
		}
	}
	return nil
}
