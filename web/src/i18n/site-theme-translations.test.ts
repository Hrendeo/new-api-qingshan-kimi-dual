import { createInstance } from 'i18next'
import { describe, expect, it } from 'vitest'

import en from './locales/en.json'
import zh from './locales/zh.json'

const LABELS = [
  'All themes',
  'Aurora Studio',
  'Aurora White Pro',
  'Violet accents on a pearl canvas',
  'Rose Cloud',
  'Orbit Pro',
  'Microsoft YaHei',
  'SimSun',
  'Songti SC',
  'KaiTi',
  'FangSong',
  'Default appearance',
  'Default language',
  'Default font',
  'Default',
  'Porcelain Rose',
  'Nocturne Jade',
  'Atelier Ink',
  'Light',
  'Dark',
  'Follow device',
  'Simplified Chinese',
  'English',
  'Follow theme font',
  'Public Sans',
  'Lora',
  'Editorial Serif',
  'System Chinese Sans',
] as const

describe('production site theme translations', () => {
  it.each([
    { language: 'zhCN', dictionary: zh },
    { language: 'en', dictionary: en },
  ])(
    'provides real locale resources for every theme control label in $language',
    ({ dictionary }) => {
      for (const key of LABELS) {
        expect(dictionary.translation).toHaveProperty(key)
        expect(dictionary.translation[key]).not.toBe('')
      }
    }
  )

  it('resolves the default language label from the actual Chinese dictionary', async () => {
    const instance = createInstance()
    await instance.init({
      lng: 'zhCN',
      fallbackLng: 'en',
      resources: { zhCN: zh, en },
    })
    expect(instance.t('Simplified Chinese')).toBe('简体中文')
    expect(instance.t('English')).toBe('英文')
    await instance.changeLanguage('en')
    expect(instance.t('Simplified Chinese')).toBe('Simplified Chinese')
  })
})
