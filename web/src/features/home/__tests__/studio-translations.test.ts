import { createInstance } from 'i18next'
import { expect, it } from 'vitest'
import en from '@/i18n/locales/en.json'
import zhCN from '@/i18n/locales/zh.json'

it('shows the branded homepage tagline when the visitor switches languages', async () => {
  const i18n = createInstance()
  const tagline = 'Studio home · A little more clarity. A lot more possibility.'
  await i18n.init({ resources: { zhCN, en }, lng: 'zhCN', fallbackLng: 'en' })

  expect(i18n.t(tagline)).toBe('少一点繁杂，多一点可能')
  await i18n.changeLanguage('en')
  expect(i18n.t(tagline)).toBe('A little more clarity. A lot more possibility.')
})
