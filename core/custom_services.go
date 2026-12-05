package core

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CustomService configures which query parameters to remove from its hosts.
type CustomService struct {
	Name            string   `json:"name"`
	Host            string   `json:"host"`
	AdditionalHosts []string `json:"additionalHosts,omitempty"`
	Parameters      []string `json:"parameters"`
	ParameterRegex  []string `json:"parameterRegex,omitempty"`
	RemoveUnknown   bool     `json:"removeUnknown,omitempty"`
	regex           []*regexp.Regexp
}

const regexEntryPrefix = "regex: "

var hostLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

func (s CustomService) HostList() []string {
	return append([]string{s.Host}, s.AdditionalHosts...)
}

func (s CustomService) ParameterEntries() []string {
	entries := slices.Clone(s.Parameters)
	for _, expression := range s.ParameterRegex {
		entries = append(entries, regexEntryPrefix+expression)
	}
	return entries
}

func (s Settings) CustomServiceCount() int { return len(s.custom) }

func (s Settings) CustomService(index int) CustomService {
	service := s.custom[index]
	service.AdditionalHosts = slices.Clone(service.AdditionalHosts)
	service.Parameters = slices.Clone(service.Parameters)
	service.ParameterRegex = slices.Clone(service.ParameterRegex)
	return service
}

// WithCustomService adds a service at index -1 or replaces the service at index.
func (s Settings) WithCustomService(index int, name, hosts, parameters string) (Settings, error) {
	if index < -1 || index >= len(s.custom) {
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
	service, err := validateCustomService(service)
	if err != nil {
		return s, err
	}
	registered := make(map[string]bool)
	for i, existing := range s.custom {
		if i != index {
			for _, host := range existing.HostList() {
				registered[customHostKey(host)] = true
			}
		}
	}
	if err := service.registerHosts(registered); err != nil {
		return s, err
	}
	next := s
	next.custom = slices.Clone(s.custom)
	if index == -1 {
		next.custom = append(next.custom, service)
	} else {
		service.RemoveUnknown = s.custom[index].RemoveUnknown
		next.custom[index] = service
	}
	if err := next.checkSettingsSize(); err != nil {
		return s, err
	}
	return next, nil
}

func (s Settings) WithCustomServiceRemovedUnknown(index int, enabled bool) (Settings, error) {
	if index < 0 || index >= len(s.custom) {
		return s, errors.New("サービスが見つかりません")
	}
	next := s
	next.custom = slices.Clone(s.custom)
	next.custom[index].RemoveUnknown = enabled
	if err := next.checkSettingsSize(); err != nil {
		return s, err
	}
	return next, nil
}

func (s Settings) WithoutCustomService(index int) Settings {
	if index >= 0 && index < len(s.custom) {
		s.custom = slices.Delete(slices.Clone(s.custom), index, index+1)
	}
	return s
}

func parameterSeparator(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune(",、，", r)
}

func validateCustomService(service CustomService) (CustomService, error) {
	service.Name = strings.TrimSpace(service.Name)
	if service.Name == "" || !utf8.ValidString(service.Name) || strings.ContainsFunc(service.Name, unicode.IsControl) {
		return CustomService{}, errors.New("サービス名を入力してください")
	}
	hosts := make([]string, 0, 1+len(service.AdditionalHosts))
	seenHosts := make(map[string]bool)
	for _, input := range service.HostList() {
		host, err := normalizeCustomHost(input)
		if err != nil {
			return CustomService{}, err
		}
		key := customHostKey(host)
		if !seenHosts[key] {
			hosts = append(hosts, host)
			seenHosts[key] = true
		}
	}
	service.Host, service.AdditionalHosts = hosts[0], hosts[1:]
	if len(service.Parameters) == 0 && len(service.ParameterRegex) == 0 {
		return CustomService{}, errors.New("削除するパラメータ名または正規表現を入力してください")
	}
	parameters := make([]string, 0, len(service.Parameters))
	seen := make(map[string]bool, len(service.Parameters))
	for _, parameter := range service.Parameters {
		name := strings.TrimSuffix(parameter, "*")
		if name == "" || !utf8.ValidString(name) || strings.ContainsFunc(name, func(r rune) bool {
			return parameterSeparator(r) || unicode.IsControl(r) || strings.ContainsRune("*?&#=", r)
		}) {
			return CustomService{}, errors.New("パラメータ名を確認してください（前方一致には末尾に * を付けます）")
		}
		if !seen[parameter] {
			parameters = append(parameters, parameter)
			seen[parameter] = true
		}
	}
	service.Parameters = parameters
	seenRegex := make(map[string]bool)
	expressions := make([]string, 0, len(service.ParameterRegex))
	for _, expression := range service.ParameterRegex {
		if seenRegex[expression] {
			continue
		}
		if expression == "" || strings.ContainsAny(expression, "\r\n") {
			return CustomService{}, errors.New("正規表現を1行で入力してください")
		}
		pattern, err := regexp.Compile(expression)
		if err != nil {
			return CustomService{}, fmt.Errorf("正規表現 %q を確認してください（%w）", expression, err)
		}
		// Prefer a full-name match even when a shorter alternative comes first.
		pattern.Longest()
		service.regex = append(service.regex, pattern)
		expressions = append(expressions, expression)
		seenRegex[expression] = true
	}
	service.ParameterRegex = expressions
	return service, nil
}

func normalizeCustomHost(input string) (string, error) {
	input = strings.TrimSpace(input)
	if strings.Contains(input, "://") {
		parsed, err := url.Parse(input)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil {
			return "", invalidCustomHost()
		}
		input = parsed.Hostname()
	}
	host := strings.TrimSuffix(strings.ToLower(input), ".")
	key := customHostKey(host)
	if len(host) > 253 || key == "" {
		return "", invalidCustomHost()
	}
	for label := range strings.SplitSeq(host, ".") {
		if !hostLabel.MatchString(label) {
			return "", invalidCustomHost()
		}
	}
	for _, alias := range []string{key, "www." + key} {
		if site, _ := siteFor(alias, ""); site != siteCount {
			return "", fmt.Errorf("組み込みサービスのホストは登録できません（%s）", host)
		}
	}
	return host, nil
}

func invalidCustomHost() error {
	return errors.New("ホスト名または http(s) のURLを入力してください（例：example.com）")
}

func (s CustomService) registerHosts(registered map[string]bool) error {
	for _, host := range s.HostList() {
		key := customHostKey(host)
		if registered[key] {
			return fmt.Errorf("別のサービスに登録済みのホストです（%s）", host)
		}
		registered[key] = true
	}
	return nil
}

func (s Settings) checkSettingsSize() error {
	if len(EncodeSettings(s)) > MaxSettingsBytes {
		return errors.New("設定ファイルが大きすぎます")
	}
	return nil
}

func customHostKey(host string) string {
	return strings.TrimPrefix(strings.TrimSuffix(host, "."), "www.")
}

func (s Settings) customServiceFor(host string) (CustomService, bool) {
	key := customHostKey(host)
	for _, service := range s.custom {
		if customHostKey(service.Host) == key {
			return service, true
		}
		for _, alias := range service.AdditionalHosts {
			if customHostKey(alias) == key {
				return service, true
			}
		}
	}
	return CustomService{}, false
}

func (s CustomService) matchesParameter(name string) bool {
	for _, parameter := range s.Parameters {
		if prefix, wildcard := strings.CutSuffix(parameter, "*"); wildcard {
			if strings.HasPrefix(name, prefix) {
				return true
			}
		} else if name == parameter {
			return true
		}
	}
	for _, pattern := range s.regex {
		match := pattern.FindStringIndex(name)
		if match != nil && match[0] == 0 && match[1] == len(name) {
			return true
		}
	}
	return false
}
