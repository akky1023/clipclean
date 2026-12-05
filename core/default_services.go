package core

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode"
)

// These are the editable host lists. Unedited services continue to use siteFor,
// which also applies its existing path restrictions and exact host matching.
var defaultHostBases = [siteCount][]string{
	X:          {"x.com", "www.x.com", "mobile.x.com", "twitter.com", "www.twitter.com", "mobile.twitter.com", "t.co"},
	Instagram:  {"instagram.com", "www.instagram.com", "m.instagram.com", "instagr.am", "www.instagr.am"},
	YouTube:    {"youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be"},
	Amazon:     {"amazon.co.jp", "amazon.com", "amazon.co.uk", "amazon.de", "amazon.fr", "amazon.it", "amazon.es", "amazon.ca", "amazon.com.au", "amazon.in", "amazon.com.mx", "amazon.com.br", "amazon.nl", "amazon.se", "amazon.pl", "amazon.sg", "amazon.ae", "amazon.sa", "amazon.com.tr", "amazon.com.be", "amazon.ie", "amazon.eg", "amazon.co.za"},
	Rakuten:    {"rakuten.co.jp", "item.rakuten.co.jp", "search.rakuten.co.jp", "product.rakuten.co.jp", "ranking.rakuten.co.jp"},
	TikTok:     {"vm.tiktok.com", "vt.tiktok.com", "tiktok.com", "m.tiktok.com"},
	GoogleMaps: {"maps.app.goo.gl", "google.com", "google.co.jp", "google.co.uk", "google.de", "google.fr", "google.com.au", "google.ca", "google.co.in", "maps.google.com", "maps.google.co.jp", "maps.google.co.uk", "maps.google.de", "maps.google.fr", "maps.google.com.au", "maps.google.ca", "maps.google.co.in"},
	Facebook:   {"facebook.com", "m.facebook.com", "mbasic.facebook.com", "web.facebook.com", "touch.facebook.com"},
}

var defaultHosts = buildDefaultHosts()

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
		return cloneCustomService(*overlay)
	}
	hosts := defaultHosts[site]
	service := CustomService{
		Name:            sites[site].label,
		Host:            hosts[0],
		AdditionalHosts: slices.Clone(hosts[1:]),
		RemoveUnknown:   s.RemovesUnknown(site),
	}
	for _, rule := range sites[site].rules {
		service.Parameters = append(service.Parameters, rule.ID)
		if !s.Removes(site, rule) {
			service.DisabledParameters = append(service.DisabledParameters, rule.ID)
		}
	}
	return service
}

func (s Settings) DefaultServiceParameterDetail(site Site, parameterIndex int) string {
	if !validDefaultSite(site) || parameterIndex < 0 {
		return ""
	}
	if overlay := s.defaultService[site]; overlay == nil {
		if parameterIndex < len(sites[site].rules) {
			return sites[site].rules[parameterIndex].Label
		}
		return ""
	}
	entries := s.defaultService[site].ParameterEntries()
	if parameterIndex >= len(entries) {
		return ""
	}
	for _, rule := range sites[site].rules {
		if entries[parameterIndex] == rule.ID {
			return rule.Label
		}
	}
	return ""
}

// WithDefaultService replaces the editable fields, retaining chip choices for
// entries whose names remain in the new list.
func (s Settings) WithDefaultService(site Site, name, hosts, parameters string) (Settings, error) {
	if !s.HasDefaultService(site) {
		return s, errors.New("サービスが見つかりません")
	}
	if len(name)+len(hosts)+len(parameters) > MaxSettingsBytes {
		return s, errors.New("設定ファイルが大きすぎます")
	}
	var hostList []string
	for _, entry := range strings.Fields(hosts) {
		if strings.Contains(entry, "://") {
			hostList = append(hostList, entry)
		} else {
			hostList = append(hostList, strings.FieldsFunc(entry, parameterSeparator)...)
		}
	}
	if len(hostList) == 0 {
		return s, invalidCustomHost()
	}
	service := CustomService{Name: name, Host: hostList[0], AdditionalHosts: hostList[1:]}
	for line := range strings.SplitSeq(parameters, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if expression, ok := strings.CutPrefix(strings.TrimLeftFunc(line, unicode.IsSpace), regexEntryPrefix); ok {
			service.ParameterRegex = append(service.ParameterRegex, expression)
		} else {
			service.Parameters = append(service.Parameters, strings.FieldsFunc(line, parameterSeparator)...)
		}
	}
	var err error
	service, err = validateService(service, site)
	if err != nil {
		return s, err
	}
	previous := s.DefaultService(site)
	service.RemoveUnknown = previous.RemoveUnknown
	for _, parameter := range service.Parameters {
		if slices.Contains(previous.DisabledParameters, parameter) {
			service.DisabledParameters = append(service.DisabledParameters, parameter)
		}
	}
	for _, expression := range service.ParameterRegex {
		if slices.Contains(previous.DisabledParameterRegex, expression) {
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
	s.remove = [siteCount]map[string]bool{}
	s.removeUnknown = [siteCount]bool{}
	return s
}

func cloneCustomService(service CustomService) CustomService {
	service.AdditionalHosts = slices.Clone(service.AdditionalHosts)
	service.Parameters = slices.Clone(service.Parameters)
	service.ParameterRegex = slices.Clone(service.ParameterRegex)
	service.DisabledParameters = slices.Clone(service.DisabledParameters)
	service.DisabledParameterRegex = slices.Clone(service.DisabledParameterRegex)
	return service
}

func (s Settings) defaultSiteFor(host, path string) (Site, bool) {
	site, pathOK := siteFor(host, path)
	if validDefaultSite(site) {
		if s.defaultDeleted[site] {
			return siteCount, false
		}
		if overlay := s.defaultService[site]; overlay != nil && !serviceHasHost(*overlay, host) {
			return siteCount, false
		}
		return site, pathOK
	}
	for i, overlay := range s.defaultService {
		if overlay != nil && !s.defaultDeleted[i] && serviceHasHost(*overlay, host) {
			return Site(i), true
		}
	}
	return siteCount, false
}

func serviceHasHost(service CustomService, host string) bool {
	for _, listed := range service.HostList() {
		if listed == host {
			return true
		}
		// Newly added hosts use the custom-service www/trailing-dot aliases.
		// Original hosts retain their exact supported variants when edited.
		if builtInHost(listed) || builtInHost(host) {
			continue
		}
		if customHostKey(listed) == customHostKey(host) {
			return true
		}
	}
	return false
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
	if defaultMatches(service, name, true) {
		return false
	}
	if defaultMatches(service, name, false) {
		return !shortShareOnly
	}
	return name != "" && service.RemoveUnknown
}

func defaultMatches(service CustomService, name string, disabled bool) bool {
	if service.matchesParameterWithState(name, disabled) {
		return true
	}
	return strings.HasPrefix(strings.ToLower(name), "utm_") &&
		slices.Contains(service.Parameters, "utm_*") &&
		slices.Contains(service.DisabledParameters, "utm_*") == disabled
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
