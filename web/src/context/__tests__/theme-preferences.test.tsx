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
import { act, cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import {
  ThemeCustomizationProvider,
  useThemeCustomization,
} from '@/context/theme-customization-provider'
import { ThemeProvider, useTheme } from '@/context/theme-provider'
import { useSiteThemePreviewScope } from '@/hooks/use-site-theme-preview'
import { initializeFrontendCache } from '@/lib/frontend-cache'
import { parseSiteTheme } from '@/lib/site-theme'
import { DEFAULT_SITE_THEME } from '@/lib/theme-customization'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

const savedPreferences = {
  'newapi:theme:v1:mode': 'dark',
  'newapi:theme:v1:preset': 'rose-garden',
  'newapi:theme:v1:font': 'serif',
  'newapi:theme:v1:radius': 'lg',
  'newapi:theme:v1:scale': 'sm',
  'newapi:theme:v1:content-layout': 'centered',
}

function ThemeControls() {
  const theme = useTheme()
  const customization = useThemeCustomization()

  return (
    <>
      <output aria-label='Theme mode'>{theme.theme}</output>
      <button type='button' onClick={() => customization.setFont('sans')}>
        Sans font
      </button>
      <button type='button' onClick={() => customization.setFont('default')}>
        Auto font
      </button>
      <button
        type='button'
        onClick={() => customization.setPreset('anthropic')}
      >
        Anthropic preset
      </button>
      <button type='button' onClick={() => customization.setPreset('default')}>
        Default preset
      </button>
      <button
        type='button'
        onClick={() => {
          theme.setTheme('dark')
          customization.setPreset('rose-garden')
          customization.setFont('serif')
          customization.setRadius('lg')
          customization.setScale('sm')
          customization.setContentLayout('centered')
        }}
      >
        Customize
      </button>
      <button
        type='button'
        onClick={() => {
          theme.resetTheme()
          customization.resetCustomization()
        }}
      >
        Reset
      </button>
    </>
  )
}

function PreviewScope() {
  useSiteThemePreviewScope()
  return null
}

function ThemeFixture({ preview = true }: { preview?: boolean }) {
  return (
    <ThemeProvider>
      <ThemeCustomizationProvider>
        {preview && <PreviewScope />}
        <ThemeControls />
      </ThemeCustomizationProvider>
    </ThemeProvider>
  )
}

beforeEach(() => {
  useSystemConfigStore.getState().setConfig({ siteTheme: DEFAULT_SITE_THEME })
  useAuthStore.getState().auth.setUser({ id: 1, username: 'admin', role: 10 })
  localStorage.clear()
})

afterEach(() => {
  cleanup()
  useAuthStore.getState().auth.reset()
  vi.restoreAllMocks()
  localStorage.clear()
  for (const cookie of document.cookie.split(';')) {
    const name = cookie.trim().split('=')[0]
    document.cookie = `${name}=; path=/; max-age=0`
  }
  document.documentElement.classList.remove('light', 'dark')
  for (const name of document.body.getAttributeNames()) {
    if (name.startsWith('data-theme-')) document.body.removeAttribute(name)
  }
})

describe('theme preference persistence', () => {
  it('starts with defaults when only shared legacy theme cookies exist', () => {
    document.cookie = 'theme_preset=ocean-breeze; path=/'
    document.cookie = 'vite-ui-theme=dark; path=/'
    document.cookie = 'theme_font=serif; path=/'
    document.cookie = 'theme_radius=xl; path=/'
    document.cookie = 'theme_scale=lg; path=/'
    document.cookie = 'theme_content_layout=centered; path=/'

    render(<ThemeFixture />)

    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('light')
    expect(document.documentElement).toHaveClass('light')
    expect(document.body).not.toHaveAttribute('data-theme-preset')
    expect(document.body).toHaveAttribute('data-theme-font', 'system')
    expect(document.body).not.toHaveAttribute('data-theme-radius')
    expect(document.body).not.toHaveAttribute('data-theme-scale')
    expect(document.body).toHaveAttribute('data-theme-content-layout', 'full')
  })

  it('restores site identity after remounting while retaining local layout', async () => {
    const user = userEvent.setup()
    const first = render(<ThemeFixture />)

    await user.click(screen.getByRole('button', { name: 'Customize' }))
    first.unmount()
    render(<ThemeFixture />)

    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('light')
    expect(document.documentElement).toHaveClass('light')
    expect(document.body).not.toHaveAttribute('data-theme-preset')
    expect(document.body).toHaveAttribute('data-theme-font', 'system')
    expect(document.body).toHaveAttribute('data-theme-radius', 'lg')
    expect(document.body).toHaveAttribute('data-theme-scale', 'sm')
    expect(document.body).toHaveAttribute(
      'data-theme-content-layout',
      'centered'
    )
    for (const [key, value] of Object.entries(savedPreferences)) {
      expect(localStorage.getItem(key)).toBe(
        [
          'newapi:theme:v1:mode',
          'newapi:theme:v1:preset',
          'newapi:theme:v1:font',
        ].includes(key)
          ? null
          : value
      )
    }
    expect(document.cookie).toBe('')
  })

  it('keeps a reset after remounting even when the legacy ocean cookie remains', async () => {
    for (const [key, value] of Object.entries(savedPreferences)) {
      localStorage.setItem(key, value)
    }
    localStorage.setItem('unrelated-preference', 'keep')
    document.cookie = 'theme_preset=ocean-breeze; path=/'
    const user = userEvent.setup()
    const first = render(<ThemeFixture />)

    await user.click(screen.getByRole('button', { name: 'Reset' }))
    first.unmount()
    render(<ThemeFixture />)

    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('light')
    expect(document.documentElement).toHaveClass('light')
    expect(document.body).not.toHaveAttribute('data-theme-preset')
    expect(document.body).toHaveAttribute('data-theme-font', 'system')
    expect(document.body).not.toHaveAttribute('data-theme-radius')
    expect(document.body).not.toHaveAttribute('data-theme-scale')
    expect(document.body).toHaveAttribute('data-theme-content-layout', 'full')
    for (const key of Object.keys(savedPreferences)) {
      expect(localStorage.getItem(key)).toBeNull()
    }
    expect(localStorage.getItem('unrelated-preference')).toBe('keep')
    expect(document.cookie).toContain('theme_preset=ocean-breeze')
  })

  it.each(['', 'unknown'])(
    'uses defaults when stored preferences are %j',
    (value) => {
      for (const key of Object.keys(savedPreferences)) {
        localStorage.setItem(key, value)
      }

      render(<ThemeFixture />)

      expect(screen.getByLabelText('Theme mode')).toHaveTextContent('light')
      expect(document.body).not.toHaveAttribute('data-theme-preset')
      expect(document.body).toHaveAttribute('data-theme-font', 'system')
      expect(document.body).not.toHaveAttribute('data-theme-radius')
      expect(document.body).not.toHaveAttribute('data-theme-scale')
      expect(document.body).toHaveAttribute('data-theme-content-layout', 'full')
    }
  )

  it('renders defaults when reading local storage fails', () => {
    vi.spyOn(localStorage, 'getItem').mockImplementation(() => {
      throw new DOMException('Storage unavailable', 'SecurityError')
    })

    render(<ThemeFixture />)

    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('light')
    expect(document.body).not.toHaveAttribute('data-theme-preset')
  })

  it('still applies and resets preferences when storage writes fail', async () => {
    vi.spyOn(localStorage, 'setItem').mockImplementation(() => {
      throw new DOMException('Storage full', 'QuotaExceededError')
    })
    vi.spyOn(localStorage, 'removeItem').mockImplementation(() => {
      throw new DOMException('Storage unavailable', 'SecurityError')
    })
    const user = userEvent.setup()
    render(<ThemeFixture />)

    await user.click(screen.getByRole('button', { name: 'Customize' }))

    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('dark')
    expect(document.body).toHaveAttribute('data-theme-preset', 'rose-garden')

    await user.click(screen.getByRole('button', { name: 'Reset' }))

    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('light')
    expect(document.body).not.toHaveAttribute('data-theme-preset')
  })

  it('ignores stale personal identity after frontend cache initialization', () => {
    for (const [key, value] of Object.entries(savedPreferences)) {
      localStorage.setItem(key, value)
    }
    localStorage.setItem('stale-ui-cache', 'old')

    initializeFrontendCache()
    initializeFrontendCache()
    render(<ThemeFixture />)

    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('light')
    expect(document.body).not.toHaveAttribute('data-theme-preset')
    for (const [key, value] of Object.entries(savedPreferences)) {
      expect(localStorage.getItem(key)).toBe(value)
    }
    expect(localStorage.getItem('stale-ui-cache')).toBeNull()
  })
})

describe('theme font selection', () => {
  it('keeps a temporary Sans preview while switching presets, then restores site font on remount', async () => {
    const user = userEvent.setup()
    const first = render(<ThemeFixture />)

    await user.click(screen.getByRole('button', { name: 'Sans font' }))
    expect(document.body).toHaveAttribute('data-theme-font', 'sans')
    expect(localStorage.getItem('newapi:theme:v1:font')).toBeNull()

    await user.click(screen.getByRole('button', { name: 'Anthropic preset' }))

    expect(document.body).toHaveAttribute('data-theme-font', 'sans')
    first.unmount()
    render(<ThemeFixture />)
    expect(document.body).toHaveAttribute('data-theme-font', 'system')
  })

  it('restores the browser font after selecting Auto and remounting', async () => {
    localStorage.setItem('newapi:theme:v1:font', 'sans')
    const user = userEvent.setup()
    const first = render(<ThemeFixture />)

    await user.click(screen.getByRole('button', { name: 'Auto font' }))

    expect(document.body).toHaveAttribute('data-theme-font', 'system')
    expect(localStorage.getItem('newapi:theme:v1:font')).toBe('sans')

    first.unmount()
    render(<ThemeFixture />)

    expect(document.body).toHaveAttribute('data-theme-font', 'system')
  })

  it('uses the preset font in Auto and restores the browser font on the default preset', async () => {
    const user = userEvent.setup()
    render(<ThemeFixture />)

    await user.click(screen.getByRole('button', { name: 'Anthropic preset' }))

    expect(document.body).toHaveAttribute('data-theme-font', 'serif')

    await user.click(screen.getByRole('button', { name: 'Default preset' }))

    expect(document.body).toHaveAttribute('data-theme-font', 'system')
    expect(localStorage.getItem('newapi:theme:v1:font')).toBeNull()
  })
})

describe('site defaults and personal preferences', () => {
  it('does not allow an administrator to preview outside the site theme editor', async () => {
    render(<ThemeFixture preview={false} />)
    await userEvent
      .setup()
      .click(screen.getByRole('button', { name: 'Customize' }))
    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('light')
    expect(document.body).not.toHaveAttribute('data-theme-preset')
    expect(document.body).toHaveAttribute('data-theme-font', 'system')
  })

  it('restores the site identity when the theme editor closes', async () => {
    const view = render(<ThemeFixture />)
    await userEvent
      .setup()
      .click(screen.getByRole('button', { name: 'Customize' }))
    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('dark')
    view.rerender(<ThemeFixture preview={false} />)
    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('light')
    expect(document.body).not.toHaveAttribute('data-theme-preset')
    expect(document.body).toHaveAttribute('data-theme-font', 'system')
  })

  it('does not allow a regular user to override the published site identity', async () => {
    useAuthStore.getState().auth.setUser({ id: 2, username: 'member', role: 1 })
    render(<ThemeFixture />)
    await userEvent
      .setup()
      .click(screen.getByRole('button', { name: 'Customize' }))
    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('light')
    expect(document.body).not.toHaveAttribute('data-theme-preset')
    expect(document.body).toHaveAttribute('data-theme-font', 'system')
  })

  it('applies site defaults and language to a first-time visitor', () => {
    useSystemConfigStore.getState().setConfig({
      siteTheme: {
        preset: 'porcelain-rose',
        mode: 'dark',
        font: 'system-cjk',
        language: 'en',
      },
    })
    render(<ThemeFixture />)

    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('dark')
    expect(document.body).toHaveAttribute('data-theme-preset', 'porcelain-rose')
    expect(document.body).toHaveAttribute('data-theme-font', 'system-cjk')
    expect(i18next.language).toBe('en')
  })

  it('falls back to site defaults when saved preferences are invalid', () => {
    useSystemConfigStore.getState().setConfig({
      siteTheme: {
        preset: 'atelier-ink',
        mode: 'dark',
        font: 'editorial',
        language: 'zh-CN',
      },
    })
    for (const key of Object.keys(savedPreferences)) {
      localStorage.setItem(key, 'invalid')
    }
    render(<ThemeFixture />)

    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('dark')
    expect(document.body).toHaveAttribute('data-theme-preset', 'atelier-ink')
    expect(document.body).toHaveAttribute('data-theme-font', 'editorial')
  })

  it('restores the site preset and font after refreshing a temporary preview', async () => {
    useSystemConfigStore.getState().setConfig({
      siteTheme: {
        ...DEFAULT_SITE_THEME,
        preset: 'porcelain-rose',
        font: 'editorial',
      },
    })
    const user = userEvent.setup()
    const first = render(<ThemeFixture />)
    await user.click(screen.getByRole('button', { name: 'Default preset' }))
    await user.click(screen.getByRole('button', { name: 'Auto font' }))
    first.unmount()
    render(<ThemeFixture />)

    expect(document.body).toHaveAttribute('data-theme-preset', 'porcelain-rose')
    expect(document.body).toHaveAttribute('data-theme-font', 'editorial')
  })

  it('follows later site updates after Reset clears personal overrides', async () => {
    const user = userEvent.setup()
    render(<ThemeFixture />)
    await user.click(screen.getByRole('button', { name: 'Customize' }))
    await user.click(screen.getByRole('button', { name: 'Reset' }))
    act(() =>
      useSystemConfigStore.getState().setConfig({
        siteTheme: {
          preset: 'nocturne-jade',
          mode: 'dark',
          font: 'system-cjk',
          language: 'en',
        },
      })
    )

    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('dark')
    expect(document.body).toHaveAttribute('data-theme-preset', 'nocturne-jade')
    expect(document.body).toHaveAttribute('data-theme-font', 'system-cjk')
    expect(localStorage.getItem('newapi:theme:v1:preset')).toBeNull()
  })

  it('cancels temporary identity previews on site updates even when storage is blocked', async () => {
    vi.spyOn(localStorage, 'setItem').mockImplementation(() => {
      throw new DOMException('Blocked')
    })
    const user = userEvent.setup()
    render(<ThemeFixture />)
    await user.click(screen.getByRole('button', { name: 'Customize' }))
    act(() =>
      useSystemConfigStore.getState().setConfig({
        siteTheme: {
          ...DEFAULT_SITE_THEME,
          preset: 'atelier-ink',
          font: 'editorial',
        },
      })
    )

    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('light')
    expect(document.body).toHaveAttribute('data-theme-preset', 'atelier-ink')
    expect(document.body).toHaveAttribute('data-theme-font', 'editorial')
  })

  it('cancels temporary previews when an administrator republishes the same settings', async () => {
    useSystemConfigStore.getState().setConfig({
      siteTheme: parseSiteTheme(
        JSON.stringify({ ...DEFAULT_SITE_THEME, revision: 'first' })
      ),
    })
    render(<ThemeFixture />)
    await userEvent
      .setup()
      .click(screen.getByRole('button', { name: 'Customize' }))
    act(() =>
      useSystemConfigStore.getState().setConfig({
        siteTheme: parseSiteTheme(
          JSON.stringify({ ...DEFAULT_SITE_THEME, revision: 'second' })
        ),
      })
    )
    expect(screen.getByLabelText('Theme mode')).toHaveTextContent('light')
    expect(document.body).not.toHaveAttribute('data-theme-preset')
    expect(document.body).toHaveAttribute('data-theme-font', 'system')
  })

  it('does not overwrite an explicit language when site language changes', async () => {
    localStorage.setItem('newapi:language:explicit', 'true')
    await i18next.changeLanguage('en')
    render(<ThemeFixture />)
    act(() =>
      useSystemConfigStore.getState().setConfig({
        siteTheme: {
          ...DEFAULT_SITE_THEME,
          language: 'zh-CN',
        },
      })
    )
    expect(i18next.language).toBe('en')
  })

  it('does not overwrite a restored account language when site language changes', async () => {
    useAuthStore.getState().auth.setUser({
      id: 1,
      username: 'test',
      role: 1,
      setting: { language: 'en' },
    })
    await i18next.changeLanguage('en')
    render(<ThemeFixture />)
    act(() =>
      useSystemConfigStore.getState().setConfig({
        siteTheme: {
          ...DEFAULT_SITE_THEME,
          language: 'zh-CN',
        },
      })
    )
    expect(i18next.language).toBe('en')
  })

  it.each([undefined, 'null', '[]', '{bad json'])(
    'uses safe defaults for malformed public theme %s',
    (value) => {
      expect(parseSiteTheme(value)).toEqual(DEFAULT_SITE_THEME)
    }
  )
})
