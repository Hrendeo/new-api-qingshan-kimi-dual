import {
  DEFAULT_SITE_THEME,
  THEME_FONT_VALUES,
  THEME_PRESET_VALUES,
  type SiteThemeDefaults,
  type ThemeFont,
  type ThemePreset,
} from '@/lib/theme-customization'

/** Convert the public option JSON into safe, supported interface defaults. */
export function parseSiteTheme(value: unknown): SiteThemeDefaults {
  if (typeof value !== 'string') return DEFAULT_SITE_THEME

  try {
    const parsed: unknown = JSON.parse(value)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return DEFAULT_SITE_THEME
    }
    const fields = parsed as Record<string, unknown>
    return {
      ...(typeof fields.revision === 'string' &&
      /^[A-Za-z0-9_-]{1,64}$/.test(fields.revision)
        ? { revision: fields.revision }
        : {}),
      preset: THEME_PRESET_VALUES.has(fields.preset as ThemePreset)
        ? (fields.preset as ThemePreset)
        : DEFAULT_SITE_THEME.preset,
      mode:
        fields.mode === 'dark' || fields.mode === 'system'
          ? fields.mode
          : DEFAULT_SITE_THEME.mode,
      language: fields.language === 'en' ? 'en' : DEFAULT_SITE_THEME.language,
      font: THEME_FONT_VALUES.has(fields.font as ThemeFont)
        ? (fields.font as ThemeFont)
        : DEFAULT_SITE_THEME.font,
    }
  } catch {
    return DEFAULT_SITE_THEME
  }
}
