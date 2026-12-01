import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance, type i18n } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { ThemeCustomizationProvider } from '@/context/theme-customization-provider'
import { ThemeProvider } from '@/context/theme-provider'
import { api } from '@/lib/api'
import { DEFAULT_SITE_THEME } from '@/lib/theme-customization'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { ThemeSettingsSection } from '../theme-settings-section'

let testI18n: i18n
let client: QueryClient
let stored = JSON.stringify(DEFAULT_SITE_THEME)

function renderSettings() {
  client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <I18nextProvider i18n={testI18n}>
      <QueryClientProvider client={client}>
        <ThemeProvider>
          <ThemeCustomizationProvider>
            <ThemeSettingsSection />
          </ThemeCustomizationProvider>
        </ThemeProvider>
      </QueryClientProvider>
    </I18nextProvider>
  )
}

beforeEach(async () => {
  useAuthStore.getState().auth.setUser({ id: 1, username: 'admin', role: 10 })
  localStorage.clear()
  document.body.removeAttribute('data-theme-preset')
  useSystemConfigStore
    .getState()
    .setConfig({ siteTheme: { ...DEFAULT_SITE_THEME } })
  stored = JSON.stringify(DEFAULT_SITE_THEME)
  testI18n = createInstance()
  await testI18n.init({
    lng: 'en',
    fallbackLng: 'en',
    resources: { en: { translation: {} }, zhCN: { translation: {} } },
  })
  vi.spyOn(api, 'get').mockImplementation(async () => ({
    data: { success: true, data: [{ key: 'SiteThemeConfig', value: stored }] },
  }))
  vi.spyOn(api, 'put').mockImplementation(async (_url, data) => {
    stored = (data as { value: string }).value
    return { data: { success: true } }
  })
})

afterEach(() => {
  cleanup()
  useAuthStore.getState().auth.reset()
  client?.clear()
  localStorage.clear()
  document.body.removeAttribute('data-theme-preset')
  useSystemConfigStore
    .getState()
    .setConfig({ siteTheme: { ...DEFAULT_SITE_THEME } })
  vi.restoreAllMocks()
})

describe('site theme settings', () => {
  it.each([
    {
      language: 'en',
      initial: ['Default', 'Light', 'Simplified Chinese', 'Follow theme font'],
      selected: ['Porcelain Rose', 'Dark', 'English', 'Editorial Serif'],
    },
    {
      language: 'zhCN',
      initial: ['默认', '日间', '简体中文', '跟随主题字体'],
      selected: ['绯樱瓷', '夜间', '英文', '编辑衬线'],
    },
  ])(
    'renders translated select labels before and after selection in $language',
    async ({ language, initial, selected }) => {
      testI18n.addResourceBundle('zhCN', 'translation', {
        Default: '默认',
        Light: '日间',
        'Simplified Chinese': '简体中文',
        'Follow theme font': '跟随主题字体',
        'Porcelain Rose': '绯樱瓷',
        Dark: '夜间',
        English: '英文',
        'Editorial Serif': '编辑衬线',
      })
      await testI18n.changeLanguage(language)
      const user = userEvent.setup()
      renderSettings()
      await waitFor(() =>
        expect(
          screen.getByRole('button', { name: 'Save site theme' })
        ).toBeEnabled()
      )
      const selects = screen.getAllByRole('combobox')
      expect(selects).toHaveLength(4)
      for (const [index, label] of initial.entries()) {
        expect(selects[index]).toHaveTextContent(label)
      }
      for (const [index, label] of selected.entries()) {
        await user.click(selects[index])
        await user.click(await screen.findByRole('option', { name: label }))
        expect(selects[index]).toHaveTextContent(label)
      }
      for (const [index, raw] of [
        'porcelain-rose',
        'dark',
        'en',
        'editorial',
      ].entries()) {
        expect(selects[index].textContent).not.toBe(raw)
      }
      expect(api.put).not.toHaveBeenCalled()
    }
  )

  it('loads the saved theme without applying it to the current browser', async () => {
    stored = JSON.stringify({ ...DEFAULT_SITE_THEME, preset: 'atelier-ink' })
    renderSettings()
    await waitFor(() =>
      expect(
        screen.getByRole('button', { name: 'Atelier Ink' })
      ).toHaveAttribute('aria-pressed', 'true')
    )
    expect(document.body).not.toHaveAttribute(
      'data-theme-preset',
      'atelier-ink'
    )
    expect(api.put).not.toHaveBeenCalled()
  })

  it('previews the selected theme locally and restores it without a server save', async () => {
    const user = userEvent.setup()
    renderSettings()
    const rose = screen.getByRole('button', { name: 'Porcelain Rose' })
    await waitFor(() => expect(rose).toBeEnabled())
    await user.click(rose)
    expect(rose).toHaveAttribute('aria-pressed', 'true')
    await user.click(
      screen.getByRole('button', { name: 'Preview in this browser' })
    )
    await waitFor(() =>
      expect(document.body).toHaveAttribute(
        'data-theme-preset',
        'porcelain-rose'
      )
    )
    expect(api.put).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Restore preview' }))
    await waitFor(() =>
      expect(document.body).not.toHaveAttribute('data-theme-preset')
    )
    expect(useSystemConfigStore.getState().config.siteTheme).toEqual(
      DEFAULT_SITE_THEME
    )
  })

  it('saves one complete config and applies it only after the server accepts it', async () => {
    const user = userEvent.setup()
    renderSettings()
    const jade = screen.getByRole('button', { name: 'Nocturne Jade' })
    await waitFor(() => expect(jade).toBeEnabled())
    await user.click(jade)
    expect(document.body).not.toHaveAttribute(
      'data-theme-preset',
      'nocturne-jade'
    )
    await user.click(screen.getByRole('button', { name: 'Save site theme' }))
    await waitFor(() => expect(api.put).toHaveBeenCalledTimes(1))
    expect(api.put).toHaveBeenCalledWith('/api/option/', {
      key: 'SiteThemeConfig',
      value: JSON.stringify({ ...DEFAULT_SITE_THEME, preset: 'nocturne-jade' }),
    })
    await waitFor(() =>
      expect(document.body).toHaveAttribute(
        'data-theme-preset',
        'nocturne-jade'
      )
    )
    expect(useSystemConfigStore.getState().config.siteTheme?.preset).toBe(
      'nocturne-jade'
    )
  })

  it('keeps the draft and current appearance when saving is rejected', async () => {
    vi.mocked(api.put).mockResolvedValue({
      data: { success: false, message: 'Save denied' },
    })
    const user = userEvent.setup()
    renderSettings()
    const rose = screen.getByRole('button', { name: 'Porcelain Rose' })
    await waitFor(() => expect(rose).toBeEnabled())
    await user.click(rose)
    await user.click(screen.getByRole('button', { name: 'Save site theme' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The theme was not saved'
    )
    expect(rose).toHaveAttribute('aria-pressed', 'true')
    expect(document.body).not.toHaveAttribute(
      'data-theme-preset',
      'porcelain-rose'
    )
    expect(useSystemConfigStore.getState().config.siteTheme).toEqual(
      DEFAULT_SITE_THEME
    )
  })

  it('blocks saving when the initial settings request fails', async () => {
    vi.mocked(api.get).mockRejectedValue(new Error('Unavailable'))
    renderSettings()
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Site settings could not be loaded'
    )
    expect(
      screen.getByRole('button', { name: 'Save site theme' })
    ).toBeDisabled()
    expect(api.put).not.toHaveBeenCalled()
  })
})

describe('studio collection and Chinese fonts', () => {
  it.each([
    ['Aurora Studio', 'aurora-studio', 'Microsoft YaHei', 'microsoft-yahei'],
    ['Aurora White Pro', 'aurora-white-pro', 'Microsoft YaHei', 'microsoft-yahei'],
    ['Rose Cloud', 'rose-cloud', 'SimSun', 'simsun'],
    ['Orbit Pro', 'orbit-pro', 'KaiTi', 'kaiti'],
  ])(
    'saves %s with a selected local Chinese font',
    async (label, preset, fontLabel, font) => {
      const user = userEvent.setup()
      renderSettings()
      const choice = screen.getByRole('button', { name: label })
      await waitFor(() => expect(choice).toBeEnabled())
      await user.click(choice)
      await user.click(screen.getAllByRole('combobox')[3])
      await user.click(await screen.findByRole('option', { name: fontLabel }))
      await user.click(screen.getByRole('button', { name: 'Save site theme' }))
      await waitFor(() => expect(api.put).toHaveBeenCalled())
      expect(JSON.parse(stored)).toEqual({
        ...DEFAULT_SITE_THEME,
        preset,
        font,
      })
      await waitFor(() =>
        expect(document.body).toHaveAttribute('data-theme-font', font)
      )
    }
  )
})
