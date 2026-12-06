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
	Name                   string            `json:"name"`
	Host                   string            `json:"host"`
	AdditionalHosts        []string          `json:"additionalHosts,omitempty"`
	Parameters             []string          `json:"parameters"`
	ParameterRegex         []string          `json:"parameterRegex,omitempty"`
	ParameterDescriptions  map[string]string `json:"parameterDescriptions,omitempty"`
	DisabledParameters     []string          `json:"disabledParameters,omitempty"`
	DisabledParameterRegex []string          `json:"disabledParameterRegex,omitempty"`
	RemoveUnknown          bool              `json:"removeUnknown,omitempty"`
	CheckFinalURL          *bool             `json:"checkFinalUrl,omitempty"`
	ExactHosts             bool              `json:"exactHosts,omitempty"` // Older settings used implicit www and trailing-dot aliases.
	regex                  []*regexp.Regexp
	domainRegex            []*regexp.Regexp
	urlRegex               []*regexp.Regexp
}

// ChecksFinalURL reports whether this service resolves redirects before cleaning.
func (s CustomService) ChecksFinalURL() bool {
	return s.CheckFinalURL != nil && *s.CheckFinalURL
}

var hostLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

func (s CustomService) HostList() []string {
	return append([]string{s.Host}, s.AdditionalHosts...)
}

func (s CustomService) ParameterEntries() []string {
	entries := slices.Clone(s.Parameters)
	for _, expression := range s.ParameterRegex {
		entries = append(entries, "/"+expression+"/")
	}
	return entries
}

func (s CustomService) ParameterRemoved(index int) bool {
	if index < len(s.Parameters) {
		return !slices.Contains(s.DisabledParameters, s.Parameters[index])
	}
	return !slices.Contains(s.DisabledParameterRegex, s.ParameterRegex[index-len(s.Parameters)])
}

func (s Settings) CustomServiceCount() int { return len(s.custom) }

func (s Settings) ChecksCustomServiceFinalURL(index int) bool {
	return s.custom[index].ChecksFinalURL()
}

func (s Settings) WithCustomServiceFinalURLCheck(index int, enabled bool) (Settings, error) {
	if index < 0 || index >= len(s.custom) {
		return s, errors.New("サービスが見つかりません")
	}
	next := s
	next.custom = slices.Clone(s.custom)
	service := cloneCustomService(s.custom[index])
	service.CheckFinalURL = boolPointer(enabled)
	next.custom[index] = service
	if err := next.checkSettingsSize(); err != nil {
		return s, err
	}
	return next, nil
}

func boolPointer(value bool) *bool { return &value }

func (s Settings) CustomServiceParameterRemoved(index, parameterIndex int) bool {
	return s.custom[index].ParameterRemoved(parameterIndex)
}

func (s Settings) CustomService(index int) CustomService {
	return cloneCustomService(s.custom[index])
}

// WithCustomService adds a service at index -1 or replaces the service at index.
func (s Settings) WithCustomService(index int, name, hosts, parameters string) (Settings, error) {
	return s.withCustomService(index, name, hosts, parameters, false)
}

// WithCustomServiceEditor saves parameter entries with optional descriptions.
func (s Settings) WithCustomServiceEditor(index int, name, hosts, parameters string) (Settings, error) {
	return s.withCustomService(index, name, hosts, parameters, true)
}

func (s Settings) withCustomService(index int, name, hosts, parameters string, editDescriptions bool) (Settings, error) {
	if index < -1 || index >= len(s.custom) {
		return s, errors.New("サービスが見つかりません")
	}
	if len(name)+len(hosts)+len(parameters) > MaxSettingsBytes {
		return s, errors.New("設定ファイルが大きすぎます")
	}
	service, err := parseService(name, hosts, parameters, siteCount, editDescriptions)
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
	for i, overlay := range s.defaultService {
		if overlay == nil || s.defaultDeleted[i] {
			continue
		}
		for _, host := range overlay.HostList() {
			registered[customHostKey(host)] = true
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
		previous := s.custom[index]
		if !editDescriptions {
			service.copyParameterDescriptions(previous)
		}
		service.RemoveUnknown = previous.RemoveUnknown
		service.CheckFinalURL = previous.CheckFinalURL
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
		next.custom[index] = service
	}
	if err := next.checkSettingsSize(); err != nil {
		return s, err
	}
	return next, nil
}

// WithCustomServiceParameterRemoved changes a listed rule without changing the others.
// Parameter indexes follow ParameterEntries: names, then regular expressions.
func (s Settings) WithCustomServiceParameterRemoved(index, parameterIndex int, enabled bool) (Settings, error) {
	if index < 0 || index >= len(s.custom) {
		return s, errors.New("サービスが見つかりません")
	}
	service := s.custom[index]
	if parameterIndex < 0 || parameterIndex >= len(service.Parameters)+len(service.ParameterRegex) {
		return s, errors.New("パラメータが見つかりません")
	}
	next := s
	next.custom = slices.Clone(s.custom)
	service.DisabledParameters = slices.Clone(service.DisabledParameters)
	service.DisabledParameterRegex = slices.Clone(service.DisabledParameterRegex)
	if parameterIndex < len(service.Parameters) {
		name := service.Parameters[parameterIndex]
		service.DisabledParameters = setDisabled(service.DisabledParameters, name, !enabled)
	} else {
		expression := service.ParameterRegex[parameterIndex-len(service.Parameters)]
		service.DisabledParameterRegex = setDisabled(service.DisabledParameterRegex, expression, !enabled)
	}
	next.custom[index] = service
	if err := next.checkSettingsSize(); err != nil {
		return s, err
	}
	return next, nil
}

func setDisabled(entries []string, name string, disabled bool) []string {
	if disabled {
		if !slices.Contains(entries, name) {
			return append(entries, name)
		}
		return entries
	}
	return slices.DeleteFunc(entries, func(entry string) bool { return entry == name })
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

func parseService(name, hosts, parameters string, site Site, editDescriptions bool) (CustomService, error) {
	var hostList []string
	for line := range strings.SplitSeq(hosts, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "/") {
			hostList = append(hostList, line)
			continue
		}
		for _, entry := range strings.Fields(line) {
			if strings.Contains(entry, "://") {
				hostList = append(hostList, entry)
			} else {
				hostList = append(hostList, strings.FieldsFunc(entry, parameterSeparator)...)
			}
		}
	}
	if len(hostList) == 0 {
		return CustomService{}, invalidCustomHost()
	}
	service := CustomService{Name: name, Host: hostList[0], AdditionalHosts: hostList[1:], ExactHosts: true}
	if err := parseParameterEntries(&service, parameters, editDescriptions); err != nil {
		return CustomService{}, err
	}
	return validateService(service, site)
}

func parseCommonParameters(parameters string) (CustomService, error) {
	service := defaultCommonService()
	service.Parameters = nil
	service.ParameterRegex = nil
	service.ParameterDescriptions = nil
	service.DisabledParameters = nil
	service.DisabledParameterRegex = nil
	service.regex = nil
	if err := parseParameterEntries(&service, parameters, true); err != nil {
		return CustomService{}, err
	}
	return validateParameterRules(service)
}

func parseParameterEntries(service *CustomService, parameters string, editDescriptions bool) error {
	for line := range strings.SplitSeq(parameters, "\n") {
		line = strings.TrimSpace(line)
		if editDescriptions {
			entry, description, annotated := splitParameterDescription(line)
			if annotated {
				if entry == "" || !strings.HasPrefix(entry, "/") && !validParameterName(entry) {
					return errors.New("説明を付けるパラメータは1行に1つずつ入力してください")
				}
				service.setParameterDescription(entry, strings.TrimSpace(description))
				line = entry
			}
		}
		if strings.HasPrefix(line, "/") {
			expression, err := delimitedPattern(line)
			if err != nil {
				return err
			}
			service.ParameterRegex = append(service.ParameterRegex, expression)
		} else if line == "regex:" || strings.HasPrefix(line, "regex: ") {
			return errors.New("正規表現は /…/ で囲んで入力してください")
		} else {
			service.Parameters = append(service.Parameters, strings.FieldsFunc(line, parameterSeparator)...)
		}
	}
	return nil
}

func (s *CustomService) copyParameterDescriptions(previous CustomService) {
	if len(previous.ParameterDescriptions) == 0 {
		return
	}
	for _, entry := range s.ParameterEntries() {
		if description, exists := previous.ParameterDescriptions[entry]; exists {
			s.setParameterDescription(entry, description)
		}
	}
}

func (s *CustomService) setParameterDescription(entry, description string) {
	if s.ParameterDescriptions == nil {
		s.ParameterDescriptions = make(map[string]string)
	}
	s.ParameterDescriptions[entry] = description
}

func delimitedPattern(entry string) (string, error) {
	if len(entry) < 3 || !strings.HasSuffix(entry, "/") {
		return "", errors.New("正規表現は /…/ で囲んで入力してください")
	}
	return entry[1 : len(entry)-1], nil
}

func validateCustomService(service CustomService) (CustomService, error) {
	return validateService(service, siteCount)
}

func migrateLegacyParameters(service *CustomService, builtIn bool) {
	parameters := make([]string, 0, len(service.Parameters))
	for _, name := range service.Parameters {
		var expression string
		if prefix, ok := strings.CutSuffix(name, "*"); ok && validParameterName(prefix) {
			expression = regexp.QuoteMeta(prefix) + "(?s:.*)"
			if builtIn && name == utm.ID {
				expression = utmRegex
			}
		} else if validParameterName(name) && (strings.HasPrefix(name, "/") || name == "regex:") {
			expression = regexp.QuoteMeta(name)
		} else {
			parameters = append(parameters, name)
			continue
		}
		service.ParameterRegex = append(service.ParameterRegex, expression)
		if slices.Contains(service.DisabledParameters, name) {
			service.DisabledParameterRegex = append(service.DisabledParameterRegex, expression)
			service.DisabledParameters = setDisabled(service.DisabledParameters, name, false)
		}
	}
	service.Parameters = parameters
}

func migrateInheritedDefaultUTM(service *CustomService) {
	if slices.Contains(service.DisabledParameterRegex, utmRegex) {
		return
	}
	service.ParameterRegex = slices.DeleteFunc(service.ParameterRegex, func(expression string) bool {
		return expression == utmRegex
	})
	delete(service.ParameterDescriptions, "/"+utmRegex+"/")
}

// Older versions stored built-in parameter names as quoted regular expressions.
func normalizeDefaultParameterExpressions(service *CustomService, site Site) {
	service.ParameterRegex = slices.DeleteFunc(service.ParameterRegex, func(expression string) bool {
		for _, rule := range sites[site].rules {
			if rule.ID == utm.ID || expression != regexp.QuoteMeta(rule.ID) {
				continue
			}
			service.Parameters = append(service.Parameters, rule.ID)
			entry := "/" + expression + "/"
			if description, ok := service.ParameterDescriptions[entry]; ok {
				if _, exists := service.ParameterDescriptions[rule.ID]; !exists {
					service.ParameterDescriptions[rule.ID] = description
				}
				delete(service.ParameterDescriptions, entry)
			}
			if slices.Contains(service.DisabledParameterRegex, expression) {
				service.DisabledParameters = append(service.DisabledParameters, rule.ID)
				service.DisabledParameterRegex = setDisabled(service.DisabledParameterRegex, expression, false)
			}
			return true
		}
		return false
	})
}

func validateService(service CustomService, allowedSite Site) (CustomService, error) {
	return validateServiceAllowEmpty(service, allowedSite, false)
}

func validateServiceAllowEmpty(service CustomService, allowedSite Site, allowEmpty bool) (CustomService, error) {
	service.Name = strings.TrimSpace(service.Name)
	if service.Name == "" || !utf8.ValidString(service.Name) || strings.ContainsFunc(service.Name, unicode.IsControl) {
		return CustomService{}, errors.New("サービス名を入力してください")
	}
	hosts := make([]string, 0, 1+len(service.AdditionalHosts))
	seenHosts := make(map[string]bool)
	for _, input := range service.HostList() {
		host := strings.TrimSpace(input)
		var pattern *regexp.Regexp
		if strings.HasPrefix(host, "/") {
			expression, err := delimitedPattern(host)
			if err != nil {
				return CustomService{}, err
			}
			pattern, err = compileServicePattern(expression)
			if err != nil {
				return CustomService{}, err
			}
		} else {
			var err error
			host, err = normalizeHostForSite(host, allowedSite)
			if err != nil {
				return CustomService{}, err
			}
		}
		key := host
		if allowedSite == siteCount && !service.ExactHosts {
			key = customHostKey(host)
		}
		if !seenHosts[key] {
			hosts = append(hosts, host)
			seenHosts[key] = true
			if pattern != nil {
				service.urlRegex = append(service.urlRegex, pattern)
			} else {
				service.domainRegex = append(service.domainRegex, compileDomainPattern(host))
			}
		}
	}
	service.Host, service.AdditionalHosts = hosts[0], hosts[1:]
	if validDefaultSite(allowedSite) {
		normalizeDefaultParameterExpressions(&service, allowedSite)
	}
	return validateParameterRulesAllowEmpty(service, allowEmpty)
}

func validateParameterRules(service CustomService) (CustomService, error) {
	return validateParameterRulesAllowEmpty(service, false)
}

func validateParameterRulesAllowEmpty(service CustomService, allowEmpty bool) (CustomService, error) {
	if !allowEmpty && len(service.Parameters) == 0 && len(service.ParameterRegex) == 0 {
		return CustomService{}, errors.New("削除するパラメータ名または正規表現を入力してください")
	}
	parameters := make([]string, 0, len(service.Parameters))
	seen := make(map[string]bool, len(service.Parameters))
	for _, parameter := range service.Parameters {
		if !validParameterName(parameter) || strings.HasPrefix(parameter, "/") || parameter == "regex:" {
			return CustomService{}, errors.New("パラメータ名を確認してください（前方一致には /utm_.*/ のように正規表現を使います）")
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
		pattern, err := compileServicePattern(expression)
		if err != nil {
			return CustomService{}, err
		}
		// Prefer a full-name match even when a shorter alternative comes first.
		pattern.Longest()
		service.regex = append(service.regex, pattern)
		expressions = append(expressions, expression)
		seenRegex[expression] = true
	}
	service.ParameterRegex = expressions
	for _, description := range service.ParameterDescriptions {
		if !utf8.ValidString(description) || strings.ContainsAny(description, "\r\n\x00") {
			return CustomService{}, invalidField("parameterDescriptions")
		}
	}
	for _, disabled := range service.DisabledParameters {
		if !slices.Contains(service.Parameters, disabled) {
			return CustomService{}, invalidField("disabledParameters")
		}
	}
	for _, disabled := range service.DisabledParameterRegex {
		if !slices.Contains(service.ParameterRegex, disabled) {
			return CustomService{}, invalidField("disabledParameterRegex")
		}
	}
	service.DisabledParameters = uniqueEntries(service.DisabledParameters)
	service.DisabledParameterRegex = uniqueEntries(service.DisabledParameterRegex)
	return service, nil
}

func validParameterName(name string) bool {
	return name != "" && utf8.ValidString(name) && !strings.ContainsFunc(name, func(r rune) bool {
		return parameterSeparator(r) || unicode.IsControl(r) || strings.ContainsRune("*?&#=", r)
	})
}

func compileServicePattern(expression string) (*regexp.Regexp, error) {
	if expression == "" || strings.ContainsAny(expression, "\r\n") {
		return nil, errors.New("正規表現を1行で入力してください")
	}
	pattern, err := regexp.Compile(expression)
	if err != nil {
		return nil, fmt.Errorf("正規表現 %q を確認してください（%w）", expression, err)
	}
	return pattern, nil
}

func uniqueEntries(entries []string) []string {
	seen := make(map[string]bool, len(entries))
	var unique []string
	for _, entry := range entries {
		if !seen[entry] {
			unique = append(unique, entry)
			seen[entry] = true
		}
	}
	return unique
}

func normalizeHostForSite(input string, allowedSite Site) (string, error) {
	input = strings.TrimSpace(input)
	if strings.Contains(input, "://") {
		parsed, err := url.Parse(input)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil {
			return "", invalidCustomHost()
		}
		input = parsed.Hostname()
	}
	base, wildcard := strings.CutPrefix(strings.ToLower(input), "*.")
	host := strings.TrimSuffix(base, ".")
	key := customHostKey(host)
	if len(host) > 253 || key == "" {
		return "", invalidCustomHost()
	}
	for label := range strings.SplitSeq(host, ".") {
		if !hostLabel.MatchString(label) {
			return "", invalidCustomHost()
		}
	}
	if wildcard {
		return "*." + host, nil
	}
	for _, alias := range []string{key, "www." + key} {
		if site, _ := siteFor(alias, ""); site != siteCount && site != allowedSite {
			return "", fmt.Errorf("組み込みサービスのホストは登録できません（%s）", host)
		}
	}
	return host, nil
}

func invalidCustomHost() error {
	return errors.New("ホスト名、*.付きのホスト名、http(s) のURL、または /…/ で囲んだ正規表現を入力してください")
}

func (s CustomService) registerHosts(registered map[string]bool) error {
	for _, host := range s.HostList() {
		key := customHostKey(host)
		if registered[key] {
			return fmt.Errorf("別のサービスに登録済みのホストです（%s）", host)
		}
	}
	for _, host := range s.HostList() {
		registered[customHostKey(host)] = true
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

func (s Settings) customServiceForHost(host, input string) (CustomService, bool) {
	for _, service := range s.custom {
		if service.matchesDomain(input) || !service.ExactHosts && service.matchesLegacyAlias(host, false) {
			return service, true
		}
	}
	return CustomService{}, false
}

func compileDomainPattern(entry string) *regexp.Regexp {
	host, wildcard := strings.CutPrefix(entry, "*.")
	prefix := `(?i:^https?://)`
	if wildcard {
		prefix += `(?:[A-Za-z0-9-]+\.)*`
	}
	return regexp.MustCompile(prefix + `(?i:` + regexp.QuoteMeta(host) + `)(?:[/?#:]|$)`)
}

func (s CustomService) matchesDomain(input string) bool {
	return slices.ContainsFunc(s.domainRegex, func(pattern *regexp.Regexp) bool {
		return pattern.MatchString(input)
	})
}

func (s CustomService) matchesLegacyAlias(host string, builtIn bool) bool {
	if builtIn && builtInHost(host) {
		return false
	}
	return slices.ContainsFunc(s.HostList(), func(listed string) bool {
		return (!builtIn || !builtInHost(listed)) && customHostKey(listed) == customHostKey(host)
	})
}

func (s CustomService) matchesURL(input string) bool {
	return slices.ContainsFunc(s.urlRegex, func(pattern *regexp.Regexp) bool {
		return pattern.MatchString(input)
	})
}

func (s Settings) serviceForURL(input string) (Site, CustomService, bool) {
	for i, overlay := range s.defaultService {
		if overlay != nil && !s.defaultDeleted[i] && overlay.matchesURL(input) {
			return Site(i), CustomService{}, true
		}
	}
	for _, service := range s.custom {
		if service.matchesURL(input) {
			return siteCount, service, true
		}
	}
	return siteCount, CustomService{}, false
}

func (s CustomService) matchesParameterWithState(name string, disabled bool) bool {
	for _, parameter := range s.Parameters {
		if slices.Contains(s.DisabledParameters, parameter) != disabled {
			continue
		}
		if name == parameter {
			return true
		}
	}
	for i, pattern := range s.regex {
		if slices.Contains(s.DisabledParameterRegex, s.ParameterRegex[i]) != disabled {
			continue
		}
		match := pattern.FindStringIndex(name)
		if match != nil && match[0] == 0 && match[1] == len(name) {
			return true
		}
	}
	return false
}

func (s CustomService) shouldRemoveParameter(name string) bool {
	if name == "" {
		return false
	}
	if (len(s.DisabledParameters) > 0 || len(s.DisabledParameterRegex) > 0) && s.matchesParameterWithState(name, true) {
		return false
	}
	return s.RemoveUnknown || s.matchesParameterWithState(name, false)
}
