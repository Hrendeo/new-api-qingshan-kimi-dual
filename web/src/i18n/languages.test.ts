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
import { describe, expect, test } from 'vitest'

import {
  INTERFACE_LANGUAGE_OPTIONS,
  convertDetectedLanguage,
  normalizeInterfaceLanguage,
} from './languages'

describe('bilingual interface language choices', () => {
  test('exposes exactly Simplified Chinese and English in shared language menus', () => {
    expect(INTERFACE_LANGUAGE_OPTIONS).toEqual([
      { code: 'zhCN', label: '简体中文' },
      { code: 'en', label: 'English' },
    ])
  })
  test.each([
    'zhCN',
    'zhTW',
    'zh',
    'zh-CN',
    'zh-TW',
    'zh-HK',
    'zh-MO',
    'zh-Hant-TW',
    'ZH_cn',
  ])(
    'normalizes current or historical Chinese %s to Simplified Chinese',
    (value) => {
      expect(convertDetectedLanguage(value)).toBe('zhCN')
      expect(normalizeInterfaceLanguage(value)).toBe('zhCN')
    }
  )
  test.each(['en', 'en-US', 'fr', 'ru', 'ja', 'vi', 'fr-FR', 'invalid', ''])(
    'normalizes unsupported or English %s to English',
    (value) => {
      expect(convertDetectedLanguage(value)).toBe('en')
      expect(normalizeInterfaceLanguage(value)).toBe('en')
    }
  )
  test('uses English when no saved language exists', () => {
    expect(normalizeInterfaceLanguage(null)).toBe('en')
    expect(normalizeInterfaceLanguage(undefined)).toBe('en')
  })
})
