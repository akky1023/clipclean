package mobile

import (
	"strings"

	"net.neomenia/clipclean/core"
)

const (
	MaxSettingsBytes = core.MaxSettingsBytes
	YouTubeSite      = int32(core.YouTube)
)

// Settings exposes the shared preferences through types supported by gomobile.
type Settings struct {
	value core.Settings
}

func Defaults() *Settings { return &Settings{} }

func Decode(json string) (*Settings, error) {
	value, err := core.DecodeSettings([]byte(json))
	if err != nil {
		return nil, err
	}
	return &Settings{value}, nil
}

func (s *Settings) Encode() string {
	return string(core.EncodeSettings(s.value))
}

func SiteCount() int32 { return int32(core.SiteCount()) }

func SiteLabel(site int32) string { return core.Site(site).Label() }

func AllowsRemovingUnknown(site int32) bool { return core.Site(site).AllowsRemovingUnknown() }

func RuleCount(site int32) int32 { return int32(len(core.Site(site).Rules())) }

func RuleID(site, rule int32) string { return core.Site(site).Rules()[rule].ID }

func RuleLabel(site, rule int32) string { return core.Site(site).Rules()[rule].Label }

func (s *Settings) EmbeddedUrls() bool { return s.value.EmbeddedURLs }

func (s *Settings) Removes(site, rule int32) bool {
	id := core.Site(site)
	return s.value.Removes(id, id.Rules()[rule])
}

func (s *Settings) RemovesUnknown(site int32) bool {
	return s.value.RemovesUnknown(core.Site(site))
}

func (s *Settings) WithEmbeddedUrls(enabled bool) *Settings {
	next := s.value
	next.EmbeddedURLs = enabled
	return &Settings{next}
}

func (s *Settings) WithRemoved(site, rule int32, enabled bool) *Settings {
	id := core.Site(site)
	return &Settings{s.value.WithRemoved(id, id.Rules()[rule], enabled)}
}

func (s *Settings) WithRemovedUnknown(site int32, enabled bool) *Settings {
	return &Settings{s.value.WithRemovedUnknown(core.Site(site), enabled)}
}

func (s *Settings) HasDefaultService(site int32) bool {
	return s.value.HasDefaultService(core.Site(site))
}

func (s *Settings) DefaultServiceName(site int32) string {
	return s.value.DefaultService(core.Site(site)).Name
}

func (s *Settings) DefaultServiceHosts(site int32) string {
	return strings.Join(s.value.DefaultService(core.Site(site)).HostList(), "\n")
}

func (s *Settings) DefaultServiceParameterEntries(site int32) string {
	return strings.Join(s.value.DefaultService(core.Site(site)).ParameterEntries(), "\n")
}

func (s *Settings) DefaultServiceParameterRemoved(site, parameterIndex int32) bool {
	return s.value.DefaultService(core.Site(site)).ParameterRemoved(int(parameterIndex))
}

func (s *Settings) DefaultServiceParameterDetail(site, parameterIndex int32) string {
	return s.value.DefaultServiceParameterDetail(core.Site(site), int(parameterIndex))
}

func (s *Settings) DefaultServiceRemovesUnknown(site int32) bool {
	return s.value.DefaultService(core.Site(site)).RemoveUnknown
}

func (s *Settings) DefaultServiceChecksRedirect(site int32) bool {
	return s.value.ChecksDefaultServiceFinalURL(core.Site(site))
}

func (s *Settings) WithDefaultServiceChecksRedirect(site int32, enabled bool) (*Settings, error) {
	next, err := s.value.WithDefaultServiceFinalURLCheck(core.Site(site), enabled)
	if err != nil {
		return nil, err
	}
	return &Settings{next}, nil
}

func (s *Settings) WithDefaultService(site int32, name, hosts, parameters string) (*Settings, error) {
	next, err := s.value.WithDefaultService(core.Site(site), name, hosts, parameters)
	if err != nil {
		return nil, err
	}
	return &Settings{next}, nil
}

func (s *Settings) WithoutDefaultService(site int32) *Settings {
	return &Settings{s.value.WithoutDefaultService(core.Site(site))}
}

func (s *Settings) WithDefaultServiceParameterRemoved(site, parameterIndex int32, enabled bool) (*Settings, error) {
	next, err := s.value.WithDefaultServiceParameterRemoved(core.Site(site), int(parameterIndex), enabled)
	if err != nil {
		return nil, err
	}
	return &Settings{next}, nil
}

func (s *Settings) WithDefaultServiceRemovedUnknown(site int32, enabled bool) (*Settings, error) {
	next, err := s.value.WithDefaultServiceRemovedUnknown(core.Site(site), enabled)
	if err != nil {
		return nil, err
	}
	return &Settings{next}, nil
}

func (s *Settings) ResetDefaultServices() *Settings {
	return &Settings{s.value.ResetDefaultServices()}
}

func (s *Settings) CommonServiceParameterEntries() string {
	return strings.Join(s.value.CommonService().ParameterEntries(), "\n")
}

func (s *Settings) CommonServiceEditorEntries() string {
	service := s.value.CommonService()
	entries := service.ParameterEntries()
	for i, entry := range entries {
		entries[i] = core.ParameterEditorLine(entry, s.value.CommonServiceParameterDetail(i))
	}
	return strings.Join(entries, "\n")
}

func (s *Settings) CommonServiceParameterRemoved(parameterIndex int32) bool {
	return s.value.CommonService().ParameterRemoved(int(parameterIndex))
}

func (s *Settings) CommonServiceParameterDetail(parameterIndex int32) string {
	return s.value.CommonServiceParameterDetail(int(parameterIndex))
}

func (s *Settings) CommonServiceRemovesUnknown() bool {
	return s.value.CommonService().RemoveUnknown
}

func (s *Settings) WithCommonServiceParameterRemoved(parameterIndex int32, enabled bool) (*Settings, error) {
	next, err := s.value.WithCommonServiceParameterRemoved(int(parameterIndex), enabled)
	if err != nil {
		return nil, err
	}
	return &Settings{next}, nil
}

func (s *Settings) WithCommonServiceRemovedUnknown(enabled bool) (*Settings, error) {
	next, err := s.value.WithCommonServiceRemovedUnknown(enabled)
	if err != nil {
		return nil, err
	}
	return &Settings{next}, nil
}

func (s *Settings) WithCommonServiceEditor(parameters string) (*Settings, error) {
	next, err := s.value.WithCommonServiceEditor(parameters)
	if err != nil {
		return nil, err
	}
	return &Settings{next}, nil
}

func (s *Settings) CustomServiceCount() int32 { return int32(s.value.CustomServiceCount()) }

func (s *Settings) CustomServiceName(index int32) string {
	return s.value.CustomService(int(index)).Name
}

func (s *Settings) CustomServiceHost(index int32) string {
	return s.value.CustomService(int(index)).Host
}

func (s *Settings) CustomServiceHosts(index int32) string {
	return strings.Join(s.value.CustomService(int(index)).HostList(), "\n")
}

func (s *Settings) CustomServiceParameters(index int32) string {
	return strings.Join(s.value.CustomService(int(index)).Parameters, " ")
}

func (s *Settings) CustomServiceParameterEntries(index int32) string {
	return strings.Join(s.value.CustomService(int(index)).ParameterEntries(), "\n")
}

func (s *Settings) CustomServiceParameterRemoved(index, parameterIndex int32) bool {
	return s.value.CustomServiceParameterRemoved(int(index), int(parameterIndex))
}

func (s *Settings) WithCustomServiceParameterRemoved(index, parameterIndex int32, enabled bool) (*Settings, error) {
	next, err := s.value.WithCustomServiceParameterRemoved(int(index), int(parameterIndex), enabled)
	if err != nil {
		return nil, err
	}
	return &Settings{next}, nil
}

func (s *Settings) CustomServiceRemovesUnknown(index int32) bool {
	return s.value.CustomService(int(index)).RemoveUnknown
}

func (s *Settings) CustomServiceChecksRedirect(index int32) bool {
	return s.value.CustomService(int(index)).ChecksFinalURL()
}

func (s *Settings) WithCustomServiceChecksRedirect(index int32, enabled bool) (*Settings, error) {
	next, err := s.value.WithCustomServiceFinalURLCheck(int(index), enabled)
	if err != nil {
		return nil, err
	}
	return &Settings{next}, nil
}

func (s *Settings) WithCustomServiceRemovedUnknown(index int32, enabled bool) (*Settings, error) {
	next, err := s.value.WithCustomServiceRemovedUnknown(int(index), enabled)
	if err != nil {
		return nil, err
	}
	return &Settings{next}, nil
}

func (s *Settings) WithCustomService(index int32, name, host, parameters string) (*Settings, error) {
	next, err := s.value.WithCustomService(int(index), name, host, parameters)
	if err != nil {
		return nil, err
	}
	return &Settings{next}, nil
}

func (s *Settings) WithoutCustomService(index int32) *Settings {
	return &Settings{s.value.WithoutCustomService(int(index))}
}

type Result struct {
	value core.Result
}

func (r *Result) Text() string { return r.value.Text }

func (r *Result) Supported() bool { return r.value.Supported }

func (r *Result) Changed() bool { return r.value.Changed }

func Clean(text string, settings *Settings) *Result {
	return &Result{core.Clean(text, settings.value)}
}
