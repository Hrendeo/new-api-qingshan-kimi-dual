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
import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, test, vi } from 'vitest'

import { resolveThemeColor } from '@/lib/theme-color'

import { getDashboardChartColors, processChartData } from '../charts'
import {
  createStudioChartTheme,
  useStudioChartColors,
  type StudioChartColors,
} from '../studio-chart-theme'

vi.mock('@/lib/theme-color', () => ({ resolveThemeColor: vi.fn() }))

const colors: StudioChartColors = {
  series: ['#6a63d8', '#ba7899', '#398d92', '#b57c41', '#676eac'],
  foreground: '#302c4a',
  mutedForeground: '#726b87',
  card: '#ffffff',
  border: '#e7e4f2',
}

const rows = Array.from({ length: 7 }, (_, index) => ({
  model_name: `model-${index}`,
  username: 'alice',
  created_at: 1767225600,
  quota: 500000,
  count: index + 1,
}))

afterEach(() => {
  vi.clearAllMocks()
  delete document.body.dataset.themePreset
  document.documentElement.classList.remove('dark')
})

describe('studio chart themes', () => {
  test('overrides canvas text and series while preserving base theme settings', () => {
    const base = {
      name: 'light',
      padding: 20,
      colorScheme: {
        default: {
          dataScheme: ['#000000'],
          palette: { axisLabelFontColor: '#89909d', successColor: '#07a35a' },
        },
      },
    }
    const result = createStudioChartTheme(base, colors)
    expect(result.padding).toBe(20)
    expect(result.colorScheme?.default).toMatchObject({
      dataScheme: colors.series,
      palette: {
        axisLabelFontColor: colors.mutedForeground,
        secondaryFontColor: colors.mutedForeground,
        primaryFontColor: colors.foreground,
        popupBackgroundColor: colors.card,
        axisGridColor: colors.border,
        discreteLegendPagerTextColor: colors.mutedForeground,
        successColor: '#07a35a',
      },
    })
    expect(base.colorScheme.default.palette.axisLabelFontColor).toBe('#89909d')
  })

  test('keeps model identity and totals stable across trend, pie and ranking', () => {
    const themed = processChartData(
      rows,
      'day',
      undefined,
      undefined,
      colors.series
    )
    const classic = processChartData(rows, 'day')
    for (const key of [
      'spec_model_line',
      'spec_pie',
      'spec_rank_bar',
    ] as const) {
      expect(themed[key].color.domain).toEqual(classic[key].color.domain)
      expect(themed[key].data).toEqual(classic[key].data)
      expect(themed[key].color.range).toEqual([
        ...colors.series,
        ...colors.series.slice(0, 3),
      ])
      expect(classic[key].color.range).toEqual(getDashboardChartColors(8))
    }
    expect(themed.totalCountDisplay).toBe(classic.totalCountDisplay)
  })

  test('leaves legacy themes on their original palette without reading CSS', () => {
    const { result } = renderHook(() => useStudioChartColors('default'))
    expect(result.current).toBeUndefined()
    expect(resolveThemeColor).not.toHaveBeenCalled()
  })

  test.each(['aurora-studio', 'aurora-white-pro', 'rose-cloud', 'orbit-pro'])(
    'tracks delayed provider attributes and light/dark changes for %s',
    async (preset) => {
      let dark = false
      vi.mocked(resolveThemeColor).mockImplementation((token) => {
        if (token.startsWith('--chart-')) return dark ? '#ded6ff' : '#6a63d8'
        return dark ? '#ada9c1' : '#726b87'
      })
      const { result, rerender } = renderHook(
        ({ theme }) => useStudioChartColors(theme),
        { initialProps: { theme: preset } }
      )
      expect(result.current).toBeUndefined()
      act(() => {
        document.body.dataset.themePreset = preset
      })
      await waitFor(() => expect(result.current?.series[0]).toBe('#6a63d8'))
      dark = true
      act(() => {
        document.documentElement.classList.add('dark')
      })
      await waitFor(() =>
        expect(result.current?.mutedForeground).toBe('#ada9c1')
      )
      rerender({ theme: 'default' })
      expect(result.current).toBeUndefined()
    }
  )
})
