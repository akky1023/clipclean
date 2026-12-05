package core

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CustomService configures which query parameters to remove from its host.
type CustomService struct {
	Name          string   `json:"name"`
	Host          string   `json:"host"`
	Parameters    []string `json:"parameters"`
	RemoveUnknown bool     `json:"removeUnknown,omitempty"`
}

var hostLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

func (s Settings) CustomServiceCount() int { return len(s.custom) }

func (s Settings) CustomService(index int) CustomService {
	service := s.custom[index]
	service.Parameters = slices.Clone(service.Parameters)
	return service
}

// WithCustomService adds a service at index -1 or replaces the service at index.
func (s Settings) WithCustomService(index int, name, host, parameters string) (Settings, error) {
	if index < -1 || index >= len(s.custom) {
		return s, errors.New("サービスが見つかりません")
	}
	service, err := validateCustomService(CustomService{
		Name: name, Host: host, Parameters: strings.FieldsFunc(parameters, parameterSeparator),
	})
	if err != nil {
		return s, err
	}
	key := customHostKey(service.Host)
	for i, existing := range s.custom {
		if i != index && customHostKey(existing.Host) == key {
			return s, duplicateCustomHost()
		}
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
	service.Host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(service.Host)), ".")
	if len(service.Host) > 253 || customHostKey(service.Host) == "" {
		return CustomService{}, invalidCustomHost()
	}
	for label := range strings.SplitSeq(service.Host, ".") {
		if !hostLabel.MatchString(label) {
			return CustomService{}, invalidCustomHost()
		}
	}
	for _, host := range []string{customHostKey(service.Host), "www." + customHostKey(service.Host)} {
		if site, _ := siteFor(host, ""); site != siteCount {
			return CustomService{}, errors.New("このホストには組み込みサービスの設定があります")
		}
	}
	if len(service.Parameters) == 0 {
		return CustomService{}, errors.New("削除するパラメータ名を入力してください")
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
	return service, nil
}

func invalidCustomHost() error {
	return errors.New("ホスト名を半角英数字で入力してください（例：example.com）")
}

func duplicateCustomHost() error {
	return errors.New("このホストはすでに登録されています")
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
	}
	return CustomService{}, false
}

func matchesCustomParameter(parameters []string, name string) bool {
	for _, parameter := range parameters {
		if prefix, wildcard := strings.CutSuffix(parameter, "*"); wildcard {
			if strings.HasPrefix(name, prefix) {
				return true
			}
		} else if name == parameter {
			return true
		}
	}
	return false
}
