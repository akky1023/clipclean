package core

import (
	"errors"
	"regexp"
	"slices"
)

const commonServiceName = "共通設定"

func defaultCommonService() CustomService {
	return CustomService{
		Name:           commonServiceName,
		Parameters:     []string{},
		ParameterRegex: []string{utmRegex},
		ParameterDescriptions: map[string]string{
			"/" + utmRegex + "/": "アクセス解析",
		},
		regex: []*regexp.Regexp{utmPattern},
	}
}

var defaultCommonRules = defaultCommonService()

// CommonService returns the global parameter rules shared by all URLs.
func (s Settings) CommonService() CustomService {
	if s.commonService == nil {
		return defaultCommonService()
	}
	return cloneCustomService(*s.commonService)
}

// CommonServiceParameterDetail returns the description associated with an entry.
func (s Settings) CommonServiceParameterDetail(parameterIndex int) string {
	service := s.CommonService()
	if parameterIndex < 0 || parameterIndex >= len(service.ParameterEntries()) {
		return ""
	}
	entry := service.ParameterEntries()[parameterIndex]
	return service.ParameterDescriptions[entry]
}

// WithCommonServiceEditor replaces the common rules while retaining choices for entries that remain.
func (s Settings) WithCommonServiceEditor(parameters string) (Settings, error) {
	previous := s.CommonService()
	service, err := parseCommonParameters(parameters)
	if err != nil {
		return s, err
	}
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
	next := s
	next.commonService = &service
	if err := next.checkSettingsSize(); err != nil {
		return s, err
	}
	return next, nil
}

func (s Settings) WithCommonServiceParameterRemoved(parameterIndex int, enabled bool) (Settings, error) {
	service := s.CommonService()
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
	next.commonService = &service
	if err := next.checkSettingsSize(); err != nil {
		return s, err
	}
	return next, nil
}

func (s Settings) WithCommonServiceRemovedUnknown(enabled bool) (Settings, error) {
	service := s.CommonService()
	service.RemoveUnknown = enabled
	next := s
	next.commonService = &service
	if err := next.checkSettingsSize(); err != nil {
		return s, err
	}
	return next, nil
}

func validateCommonService(service CustomService) (CustomService, error) {
	service.Name = commonServiceName
	service.Host = ""
	service.AdditionalHosts = nil
	validated, err := validateParameterRules(service)
	if err != nil {
		return CustomService{}, err
	}
	return validated, nil
}

func (s Settings) commonServiceOverrides(name string) bool {
	service := s.commonServiceForMatching()
	return (len(service.DisabledParameters) > 0 || len(service.DisabledParameterRegex) > 0) && service.matchesParameterWithState(name, true)
}

func (s Settings) commonServiceRemoves(name string) bool {
	service := s.commonServiceForMatching()
	return name != "" && (service.RemoveUnknown || service.matchesParameterWithState(name, false))
}

func (s Settings) commonServiceForMatching() CustomService {
	if s.commonService == nil {
		return defaultCommonRules
	}
	return *s.commonService
}

func (s Settings) explicitlyKeepsParameter(site Site, custom CustomService, name string) bool {
	if site == siteCount {
		return (len(custom.DisabledParameters) > 0 || len(custom.DisabledParameterRegex) > 0) && custom.matchesParameterWithState(name, true)
	}
	if overlay := s.defaultService[site]; overlay != nil {
		return (len(overlay.DisabledParameters) > 0 || len(overlay.DisabledParameterRegex) > 0) && overlay.matchesParameterWithState(name, true)
	}
	for _, rule := range sites[site].rules {
		if rule.matchesParameter(name) {
			if rule.ID == utm.ID {
				value, configured := s.remove[site][rule.ID]
				return configured && !value
			}
			return !s.Removes(site, rule)
		}
	}
	return false
}

func explicitlyRemovesParameter(site Site, custom CustomService, name string, settings Settings) bool {
	if site == siteCount {
		return custom.matchesParameterWithState(name, false)
	}
	if overlay := settings.defaultService[site]; overlay != nil {
		return overlay.matchesParameterWithState(name, false)
	}
	for _, rule := range sites[site].rules {
		if rule.matchesParameter(name) {
			if rule.ID == utm.ID {
				value, configured := settings.remove[site][rule.ID]
				return configured && value
			}
			return settings.Removes(site, rule)
		}
	}
	return false
}
