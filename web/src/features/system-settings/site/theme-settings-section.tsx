/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  DEFAULT_SITE_THEME,
  THEME_PRESETS,
  type SiteThemeDefaults,
} from '@/lib/theme-customization'

import { useSystemOptions } from '../hooks/use-system-options'
import { useUpdateOption } from '../hooks/use-update-option'

const CONFIG_KEY = 'SiteThemeConfig'

const PRESET_SWATCHES: Record<string, string> = {
  default: 'bg-sky-500',
  'porcelain-rose': 'bg-rose-400',
  'nocturne-jade': 'bg-emerald-600',
  'atelier-ink': 'bg-amber-500',
}

const PRESET_LABELS: Record<string, string> = {
  default: 'Default',
  'porcelain-rose': 'Porcelain Rose',
  'nocturne-jade': 'Nocturne Jade',
  'atelier-ink': 'Atelier Ink',
}

function readConfig(raw: string | undefined): SiteThemeDefaults {
  if (!raw) return DEFAULT_SITE_THEME
  try {
    const value = JSON.parse(raw) as Partial<SiteThemeDefaults>
    return {
      preset: THEME_PRESETS.some((preset) => preset.value === value.preset)
        ? value.preset!
        : DEFAULT_SITE_THEME.preset,
      mode:
        value.mode === 'dark' || value.mode === 'system'
          ? value.mode
          : DEFAULT_SITE_THEME.mode,
      language: value.language === 'en' ? 'en' : 'zh-CN',
      font:
        value.font === 'sans' ||
        value.font === 'serif' ||
        value.font === 'editorial'
          ? value.font
          : DEFAULT_SITE_THEME.font,
    }
  } catch {
    return DEFAULT_SITE_THEME
  }
}

export function ThemeSettingsSection() {
  const { t } = useTranslation()
  const options = useSystemOptions()
  const updateOption = useUpdateOption()
  const storedValue = options.data?.data.find(
    (option) => option.key === CONFIG_KEY
  )?.value
  const [settings, setSettings] = useState<SiteThemeDefaults>(() =>
    readConfig(storedValue)
  )

  useEffect(() => {
    setSettings(readConfig(storedValue))
  }, [storedValue])

  const save = () =>
    updateOption.mutate({ key: CONFIG_KEY, value: JSON.stringify(settings) })

  return (
    <section className='space-y-6'>
      <header className='space-y-1'>
        <h2 className='text-lg font-semibold'>{t('Site theme')}</h2>
        <p className='text-muted-foreground text-sm'>
          {t('Set the default appearance for new visitors. Visitors can still choose their own.')}
        </p>
      </header>

      <fieldset className='space-y-3'>
        <legend className='text-sm font-medium'>{t('Default theme')}</legend>
        <div className='grid gap-3 sm:grid-cols-2 xl:grid-cols-4'>
          {THEME_PRESETS.filter((preset) =>
            ['default', 'porcelain-rose', 'nocturne-jade', 'atelier-ink'].includes(
              preset.value
            )
          ).map((preset) => (
            <button
              key={preset.value}
              type='button'
              aria-pressed={settings.preset === preset.value}
              onClick={() =>
                setSettings((current) => ({
                  ...current,
                  preset: preset.value,
                }))
              }
              className='border-border hover:border-primary/60 focus-visible:ring-ring flex min-h-20 items-center gap-3 rounded-md border px-3 text-left focus-visible:ring-2 focus-visible:outline-none'
            >
              <span
                aria-hidden='true'
                className={`size-4 shrink-0 rounded-full ${PRESET_SWATCHES[preset.value]}`}
              />
              <span className='min-w-0 text-sm font-medium'>
                {t(PRESET_LABELS[preset.value] ?? preset.name)}
              </span>
              {settings.preset === preset.value && (
                <span className='text-muted-foreground ml-auto text-xs'>
                  {t('Selected')}
                </span>
              )}
            </button>
          ))}
        </div>
      </fieldset>

      <div className='grid gap-5 sm:grid-cols-2'>
        <label className='space-y-2'>
          <span className='block text-sm font-medium'>{t('Default appearance')}</span>
          <Select
            value={settings.mode}
            onValueChange={(mode) =>
              mode &&
              setSettings((current) => ({
                ...current,
                mode: mode as SiteThemeDefaults['mode'],
              }))
            }
          >
            <SelectTrigger className='w-full'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='light'>{t('Light')}</SelectItem>
              <SelectItem value='dark'>{t('Dark')}</SelectItem>
              <SelectItem value='system'>{t('System')}</SelectItem>
            </SelectContent>
          </Select>
        </label>

        <label className='space-y-2'>
          <span className='block text-sm font-medium'>{t('Default language')}</span>
          <Select
            value={settings.language}
            onValueChange={(language) =>
              language &&
              setSettings((current) => ({
                ...current,
                language: language as SiteThemeDefaults['language'],
              }))
            }
          >
            <SelectTrigger className='w-full'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='zh-CN'>{t('Simplified Chinese')}</SelectItem>
              <SelectItem value='en'>{t('English')}</SelectItem>
            </SelectContent>
          </Select>
        </label>

        <label className='space-y-2'>
          <span className='block text-sm font-medium'>{t('Default font')}</span>
          <Select
            value={settings.font}
            onValueChange={(font) =>
              font &&
              setSettings((current) => ({
                ...current,
                font: font as SiteThemeDefaults['font'],
              }))
            }
          >
            <SelectTrigger className='w-full'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='default'>{t('System default')}</SelectItem>
              <SelectItem value='sans'>Public Sans</SelectItem>
              <SelectItem value='serif'>Lora</SelectItem>
              <SelectItem value='editorial'>{t('Editorial Serif')}</SelectItem>
            </SelectContent>
          </Select>
        </label>
      </div>

      <div className='flex justify-end'>
        <Button onClick={save} disabled={updateOption.isPending}>
          {updateOption.isPending ? t('Saving...') : t('Save site theme')}
        </Button>
      </div>
    </section>
  )
}
