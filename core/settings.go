package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"unicode/utf8"
)

const MaxSettingsBytes = 64 * 1024

// Settings holds URL cleaning preferences. Its zero value uses the defaults.
type Settings struct {
	EmbeddedURLs         bool
	removeUnknown        [siteCount]bool
	removeUnknownSet     [siteCount]bool
	checkDefaultFinalURL [siteCount]*bool
	remove               [siteCount]map[string]bool
	custom               []CustomService
	defaultService       [siteCount]*CustomService
	defaultDeleted       [siteCount]bool
	commonService        *CustomService
}

func (s Settings) Removes(site Site, rule Rule) bool {
	if value, ok := s.remove[site][rule.ID]; ok {
		return value
	}
	if rule.ID == utm.ID {
		return false
	}
	return rule.RemoveByDefault
}

func (s Settings) RemovesUnknown(site Site) bool {
	if site == Instagram && !s.removeUnknownSet[site] {
		return true
	}
	return site.AllowsRemovingUnknown() && s.removeUnknown[site]
}

func (s Settings) WithRemoved(site Site, rule Rule, enabled bool) Settings {
	options := maps.Clone(s.remove[site])
	if options == nil {
		options = make(map[string]bool)
	}
	options[rule.ID] = enabled
	s.remove[site] = options
	return s
}

func (s Settings) WithRemovedUnknown(site Site, enabled bool) Settings {
	s.removeUnknown[site] = site.AllowsRemovingUnknown() && enabled
	s.removeUnknownSet[site] = true
	return s
}

type settingsFile struct {
	Version        int                    `json:"version"`
	EmbeddedURLs   bool                   `json:"embeddedUrls"`
	Sites          map[string]siteOptions `json:"sites"`
	CustomServices []CustomService        `json:"customServices,omitempty"`
	CommonService  *CustomService         `json:"commonService,omitempty"`
}

type siteOptions struct {
	RemoveUnknown    bool            `json:"removeUnknown"`
	RemoveUnknownSet bool            `json:"removeUnknownSet,omitempty"`
	CheckFinalURL    *bool           `json:"checkFinalUrl,omitempty"`
	Remove           map[string]bool `json:"remove"`
	Service          *CustomService  `json:"service,omitempty"`
	Deleted          bool            `json:"deleted,omitempty"`
}

func EncodeSettings(s Settings) []byte {
	commonService := s.commonService
	if commonService == nil {
		commonService = &defaultCommonRules
	}
	file := settingsFile{Version: 1, EmbeddedURLs: s.EmbeddedURLs, Sites: make(map[string]siteOptions), CustomServices: s.custom, CommonService: commonService}
	for index, site := range sites {
		rules := make(map[string]bool, len(site.rules))
		for _, rule := range site.rules {
			if rule.ID == utm.ID {
				if value, configured := s.remove[index][rule.ID]; configured {
					rules[rule.ID] = value
				}
				continue
			}
			rules[rule.ID] = s.Removes(Site(index), rule)
		}
		file.Sites[site.id] = siteOptions{
			RemoveUnknown:    s.RemovesUnknown(Site(index)),
			RemoveUnknownSet: s.removeUnknownSet[index],
			CheckFinalURL:    s.checkDefaultFinalURL[index],
			Remove:           rules,
			Service:          s.defaultService[index],
			Deleted:          s.defaultDeleted[index],
		}
	}
	data, _ := json.MarshalIndent(file, "", "  ") // Only maps, strings, booleans and integers.
	return append(data, '\n')
}

type jsonObject map[string]json.RawMessage

func decodeObject(data []byte, field string) (jsonObject, error) {
	var object jsonObject
	if json.Unmarshal(data, &object) != nil || object == nil {
		return nil, invalidField(field)
	}
	return object, nil
}

func readBool(object jsonObject, field string) (bool, error) {
	switch string(object[field]) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, invalidField(field)
	}
}

func invalidField(field string) error {
	return fmt.Errorf("設定項目が正しくありません（%s）", field)
}

func DecodeSettings(data []byte) (Settings, error) {
	var s Settings
	if len(data) > MaxSettingsBytes {
		return s, fmt.Errorf("設定ファイルが大きすぎます")
	}
	if !utf8.Valid(data) {
		return s, fmt.Errorf("設定ファイルをUTF-8として読み込めません")
	}
	root, err := decodeObject(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), "JSON")
	if err != nil {
		return s, err
	}
	if string(root["version"]) != "1" {
		return s, fmt.Errorf("対応していない設定ファイルの形式です")
	}
	_, hasCommonService := root["commonService"]
	s.EmbeddedURLs, err = readBool(root, "embeddedUrls")
	if err != nil {
		return Settings{}, err
	}
	options, err := decodeObject(root["sites"], "sites")
	if err != nil {
		return Settings{}, err
	}
	for i, site := range sites {
		if _, present := options[site.id]; !present && Site(i) > YouTube {
			continue // Version 1 files written before this service was added.
		}
		entry, err := decodeObject(options[site.id], site.id)
		if err != nil {
			return Settings{}, err
		}
		removeUnknown, err := readBool(entry, "removeUnknown")
		if err != nil {
			return Settings{}, err
		}
		if _, present := entry["removeUnknownSet"]; present {
			set, err := readBool(entry, "removeUnknownSet")
			if err != nil {
				return Settings{}, err
			}
			s.removeUnknownSet[i] = set
		} else if Site(i) == Instagram && !removeUnknown {
			// Version 1 wrote false even when the user never changed this option.
			// Migrate the unedited Instagram default to its new behavior.
			if _, editedService := entry["service"]; !editedService {
				removeUnknown = true
			}
		}
		s.removeUnknown[i] = removeUnknown
		rules, err := decodeObject(entry["remove"], "remove")
		if err != nil {
			return Settings{}, err
		}
		s.remove[i] = make(map[string]bool)
		for _, rule := range site.rules {
			if _, present := rules[rule.ID]; present {
				value, err := readBool(rules, rule.ID)
				if err != nil {
					return Settings{}, err
				}
				// Old files stored the enabled default for UTM on every service.
				// Keep only explicit false values as per-service exceptions.
				if rule.ID != utm.ID || hasCommonService || !value {
					s.remove[i][rule.ID] = value
				}
			}
		}
		if _, present := entry["deleted"]; present {
			s.defaultDeleted[i], err = readBool(entry, "deleted")
			if err != nil {
				return Settings{}, err
			}
		}
		if raw, present := entry["checkFinalUrl"]; present {
			var check bool
			if err := json.Unmarshal(raw, &check); err != nil {
				return Settings{}, invalidField("checkFinalUrl")
			}
			s.checkDefaultFinalURL[i] = &check
		}
		if raw, present := entry["service"]; present {
			var service CustomService
			if err := json.Unmarshal(raw, &service); err != nil {
				return Settings{}, invalidField("service")
			}
			if !service.ExactHosts {
				service.Host = DefaultHostLabel(Site(i), service.Host)
				for index, host := range service.AdditionalHosts {
					service.AdditionalHosts[index] = DefaultHostLabel(Site(i), host)
				}
			}
			migrateLegacyParameters(&service, true)
			if !hasCommonService {
				migrateInheritedDefaultUTM(&service)
			}
			service, err = validateServiceAllowEmpty(service, Site(i), len(service.Parameters)+len(service.ParameterRegex) == 0)
			if err != nil {
				return Settings{}, err
			}
			s.defaultService[i] = &service
		}
	}
	if raw, present := root["commonService"]; present {
		var service CustomService
		if err := json.Unmarshal(raw, &service); err != nil {
			return Settings{}, invalidField("commonService")
		}
		service, err = validateCommonService(service)
		if err != nil {
			return Settings{}, err
		}
		s.commonService = &service
	}
	if raw, present := root["customServices"]; present {
		var services []CustomService
		if err := json.Unmarshal(raw, &services); err != nil || services == nil {
			return Settings{}, invalidField("customServices")
		}
		hosts := make(map[string]bool, len(services))
		for _, service := range services {
			migrateLegacyParameters(&service, false)
			service, err := validateCustomService(service)
			if err != nil {
				return Settings{}, err
			}
			if err := service.registerHosts(hosts); err != nil {
				return Settings{}, err
			}
			s.custom = append(s.custom, service)
		}
		if err := s.checkSettingsSize(); err != nil {
			return Settings{}, err
		}
	}
	if err := s.validateDefaultState(); err != nil {
		return Settings{}, err
	}
	return s, nil
}
