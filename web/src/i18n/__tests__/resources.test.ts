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
import { createInstance } from 'i18next'
import { describe, expect, test } from 'vitest'

import fullEnglish from '../locales/en.json'
import fullChinese from '../locales/zh.json'
import { resources } from '../resources'

describe('compact bilingual resources', () => {
  test('reconstructs every English value exactly and preserves the Chinese dictionary', () => {
    expect(resources.en).toEqual(fullEnglish)
    expect(resources.zhCN).toEqual(fullChinese)
  })

  test('preserves translations with interpolation, defaults, counts, punctuation and language switching', async () => {
    const compact = createInstance()
    const baseline = createInstance()
    const options = {
      lng: 'en',
      fallbackLng: 'en',
      nsSeparator: false as const,
      interpolation: { escapeValue: false },
    }
    await compact.init({ ...options, resources })
    await baseline.init({
      ...options,
      resources: { en: fullEnglish, zhCN: fullChinese },
    })
    for (const language of ['en', 'zhCN', 'en']) {
      await compact.changeLanguage(language)
      await baseline.changeLanguage(language)
      for (const key of Object.keys(fullEnglish.translation)) {
        const values = {
          count: 2,
          name: 'Example',
          value: '42',
          defaultValue: 'Explicit fallback',
        }
        expect(compact.t(key, values)).toBe(baseline.t(key, values))
      }
      expect(
        compact.t('missing-test-key', { defaultValue: 'Safe fallback' })
      ).toBe('Safe fallback')
    }
  })
})
