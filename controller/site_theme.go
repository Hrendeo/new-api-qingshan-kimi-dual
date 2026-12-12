package controller

import (
	"errors"
	"slices"

	"github.com/QuantumNous/new-api/common"
)

const defaultSiteThemeConfig = `{"preset":"default","mode":"light","language":"zh-CN","font":"default"}`

func normalizeSiteThemeConfig(raw string) (string, error) {
	invalid := errors.New("Invalid site theme configuration")
	if len(raw) > 1024 {
		return "", invalid
	}

	var fields map[string]string
	if err := common.UnmarshalJsonStr(raw, &fields); err != nil || (len(fields) != 4 && len(fields) != 5) {
		return "", invalid
	}
	if len(fields) == 5 {
		if _, ok := fields["revision"]; !ok {
			return "", invalid
		}
	}
	if revision, ok := fields["revision"]; ok {
		if len(revision) == 0 || len(revision) > 64 {
			return "", invalid
		}
		for _, char := range revision {
			if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_') {
				return "", invalid
			}
		}
	}
	if !slices.Contains([]string{
		"default", "porcelain-rose", "nocturne-jade", "atelier-ink",
		"anthropic", "simple-large", "underground", "rose-garden", "lake-view",
		"sunset-glow", "forest-whisper", "ocean-breeze", "lavender-dream",
		"aurora-studio", "rose-cloud", "orbit-pro", "aurora-white-pro",
	}, fields["preset"]) {
		return "", invalid
	}
	if !slices.Contains([]string{"light", "dark", "system"}, fields["mode"]) {
		return "", invalid
	}
	if !slices.Contains([]string{"zh-CN", "en"}, fields["language"]) {
		return "", invalid
	}
	if !slices.Contains([]string{"default", "sans", "serif", "editorial", "system-cjk", "microsoft-yahei", "simsun", "songti", "kaiti", "fangsong"}, fields["font"]) {
		return "", invalid
	}

	encoded, err := common.Marshal(fields)
	if err != nil {
		return "", invalid
	}
	return string(encoded), nil
}

func publicSiteThemeConfig(raw string) string {
	normalized, err := normalizeSiteThemeConfig(raw)
	if err != nil {
		return defaultSiteThemeConfig
	}
	return normalized
}
