package core

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestCustomServiceParameterDescriptions(t *testing.T) {
	const hosts = "example.com"
	const input = "ref:参照元: 広告、メール\r\n/utm_.*/:トラッキング / URL /\r\nlegacy,plain"
	settings, err := (Settings{}).WithCustomServiceEditor(-1, "Example", hosts, input)
	if err != nil {
		t.Fatal(err)
	}
	settings, err = DecodeSettings(EncodeSettings(settings))
	if err != nil {
		t.Fatal(err)
	}
	service := settings.CustomService(0)
	wantEntries := []string{"ref", "legacy", "plain", "/utm_.*/"}
	wantDescriptions := map[string]string{"ref": "参照元: 広告、メール", "/utm_.*/": "トラッキング / URL /"}
	if !slices.Equal(service.ParameterEntries(), wantEntries) || !maps.Equal(service.ParameterDescriptions, wantDescriptions) {
		t.Fatalf("wrong entries or descriptions: %v, %v", service.ParameterEntries(), service.ParameterDescriptions)
	}
	service.ParameterDescriptions["ref"] = "mutation"
	plainEdit, err := settings.WithCustomService(0, "Example", hosts, strings.Join(wantEntries, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(plainEdit.CustomService(0).ParameterDescriptions, wantDescriptions) {
		t.Fatal("editing through the plain entry point discarded descriptions")
	}
	if got := cleanWithoutRedirectCheck("https://example.com/?ref=1&utm_medium=2&other=3", plainEdit).Text; got != "https://example.com/?other=3" {
		t.Errorf("descriptions affected matching: %q", got)
	}
}

func TestParameterEditorKeepsExistingColonRules(t *testing.T) {
	const hosts = "example.com"
	settings, err := (Settings{}).WithCustomService(-1, "Example", hosts, "key:part\n/a/:b/")
	if err != nil {
		t.Fatal(err)
	}
	settings, err = settings.WithCustomServiceParameterRemoved(0, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	entries := settings.CustomService(0).ParameterEntries()
	lines := []string{ParameterEditorLine(entries[0], "literal"), ParameterEditorLine(entries[1], "regular expression")}
	edited, err := settings.WithCustomServiceEditor(0, "Example", hosts, strings.Join(lines, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	service := edited.CustomService(0)
	if !slices.Equal(service.ParameterEntries(), entries) || service.ParameterRemoved(1) {
		t.Fatalf("edited rules or chip state changed: %v; regex enabled: %t", service.ParameterEntries(), service.ParameterRemoved(1))
	}
}

func TestDefaultServiceParameterDescriptionCanBeCleared(t *testing.T) {
	initial := Settings{}
	service := initial.DefaultService(YouTube)
	entries := service.ParameterEntries()
	lines := make([]string, len(entries))
	for i, entry := range entries {
		lines[i] = ParameterEditorLine(entry, initial.DefaultServiceParameterDetail(YouTube, i))
	}
	lines[0] = ParameterEditorLine(entries[0], "")
	last := len(entries) - 1
	lines[last] = ParameterEditorLine(entries[last], "キャンペーン計測")
	edited, err := initial.WithDefaultServiceEditor(YouTube, service.Name, strings.Join(service.HostList(), "\n"), strings.Join(lines, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	edited, err = DecodeSettings(EncodeSettings(edited))
	if err != nil {
		t.Fatal(err)
	}
	if cleared, modified := edited.DefaultServiceParameterDetail(YouTube, 0), edited.DefaultServiceParameterDetail(YouTube, last); cleared != "" || modified != "キャンペーン計測" {
		t.Fatalf("cleared detail = %q, modified detail = %q", cleared, modified)
	}
	if got := edited.ResetDefaultServices().DefaultServiceParameterDetail(YouTube, last); got != initial.DefaultServiceParameterDetail(YouTube, last) {
		t.Errorf("reset detail = %q", got)
	}
}
