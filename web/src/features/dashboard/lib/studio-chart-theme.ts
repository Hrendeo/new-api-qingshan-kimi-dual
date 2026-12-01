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
import type { ITheme } from '@visactor/vchart'
import { useEffect, useState } from 'react'

import { resolveThemeColor } from '@/lib/theme-color'

export interface StudioChartColors {
  series: string[]
  foreground: string
  mutedForeground: string
  card: string
  border: string
}

export function createStudioChartTheme(
  baseTheme: ITheme,
  colors: StudioChartColors
): ITheme {
  const defaultScheme = baseTheme.colorScheme?.default
  const palette =
    defaultScheme && !Array.isArray(defaultScheme)
      ? defaultScheme.palette
      : undefined

  return {
    ...baseTheme,
    colorScheme: {
      ...baseTheme.colorScheme,
      default: {
        dataScheme: colors.series,
        palette: {
          ...palette,
          backgroundColor: colors.card,
          popupBackgroundColor: colors.card,
          primaryFontColor: colors.foreground,
          secondaryFontColor: colors.mutedForeground,
          tertiaryFontColor: colors.mutedForeground,
          axisLabelFontColor: colors.mutedForeground,
          axisGridColor: colors.border,
          axisDomainColor: colors.border,
          discreteLegendPagerTextColor: colors.mutedForeground,
          discreteLegendPagerHandlerColor: colors.foreground,
        },
      },
    },
  }
}

export function useStudioChartColors(
  preset: string
): StudioChartColors | undefined {
  const [colors, setColors] = useState<StudioChartColors>()

  useEffect(() => {
    if (
      preset !== 'aurora-studio' &&
      preset !== 'rose-cloud' &&
      preset !== 'orbit-pro' &&
      preset !== 'aurora-white-pro'
    ) {
      setColors(undefined)
      return
    }

    const update = () => {
      // Provider effects can apply the body attribute after chart effects.
      if (document.body.dataset.themePreset !== preset) {
        setColors(undefined)
        return
      }
      const series = [1, 2, 3, 4, 5].map((index) =>
        resolveThemeColor(`--chart-${index}`)
      )
      const foreground = resolveThemeColor('--foreground')
      const mutedForeground = resolveThemeColor('--muted-foreground')
      const card = resolveThemeColor('--card')
      const border = resolveThemeColor('--border')
      if (
        series.every((color): color is string => Boolean(color)) &&
        foreground &&
        mutedForeground &&
        card &&
        border
      ) {
        setColors({ series, foreground, mutedForeground, card, border })
      } else {
        setColors(undefined)
      }
    }

    update()
    const observer = new MutationObserver(update)
    observer.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['class'],
    })
    observer.observe(document.body, {
      attributes: true,
      attributeFilter: ['data-theme-preset'],
    })
    return () => observer.disconnect()
  }, [preset])

  return colors
}
