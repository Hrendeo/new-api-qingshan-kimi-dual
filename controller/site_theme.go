package controller

import (
	"errors"
	"slices"

	"github.com/QuantumNous/new-api/common"
)

const defaultSiteThemeConfig = `{"preset":"default","mode":"light","language":"zh-CN","font":"default"}`

func parseSiteThemeConfig(raw string) (map[string]string, error) {
	invalid := errors.New("Invalid site theme configuration")
	if len(raw) > 1024 {
		return nil, invalid
	}

	var fields map[string]string
	if err := common.UnmarshalJsonStr(raw, &fields); err != nil || (len(fields) != 4 && len(fields) != 5) {
		return nil, invalid
	}
	if len(fields) == 5 {
		if _, ok := fields["revision"]; !ok {
			return nil, invalid
		}
	}
	if revision, ok := fields["revision"]; ok {
		if len(revision) == 0 || len(revision) > 64 {
			return nil, invalid
		}
		for _, char := range revision {
			if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_') {
				return nil, invalid
			}
		}
	}
	if !slices.Contains([]string{
		"default", "porcelain-rose", "nocturne-jade", "atelier-ink",
		"anthropic", "simple-large", "underground", "rose-garden", "lake-view",
		"sunset-glow", "forest-whisper", "ocean-breeze", "lavender-dream", "aurora-studio", "rose-cloud", "orbit-pro",
		"aurora-white-pro",
	}, fields["preset"]) {
		return nil, invalid
	}
	if !slices.Contains([]string{"light", "dark", "system"}, fields["mode"]) {
		return nil, invalid
	}
	if !slices.Contains([]string{"zh-CN", "en"}, fields["language"]) {
		return nil, invalid
	}
	if !slices.Contains([]string{"default", "sans", "serif", "editorial", "system-cjk", "microsoft-yahei", "simsun", "songti", "kaiti", "fangsong"}, fields["font"]) {
		return nil, invalid
	}

	return fields, nil
}

func normalizeSiteThemeConfig(raw string) (string, error) {
	fields, err := parseSiteThemeConfig(raw)
	if err != nil {
		return "", err
	}
	encoded, err := common.Marshal(fields)
	return string(encoded), err
}

// publishSiteThemeConfig stamps every administrator save, including unchanged
// defaults, so open pages can distinguish a publication from a local preview.
func publishSiteThemeConfig(raw string) (string, error) {
	fields, err := parseSiteThemeConfig(raw)
	if err != nil {
		return "", err
	}
	fields["revision"] = common.GetUUID()
	encoded, err := common.Marshal(fields)
	return string(encoded), err
}

func publicSiteThemeConfig(raw string) string {
	normalized, err := normalizeSiteThemeConfig(raw)
	if err != nil {
		return defaultSiteThemeConfig
	}
	return normalized
}
