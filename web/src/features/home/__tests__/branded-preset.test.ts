import { describe, expect, it } from 'vitest'

import { isBrandedHomePreset, isStudioHomePreset } from '../lib/branded-preset'

describe('branded homepage preset selection', () => {
  it.each(['aurora-studio', 'rose-cloud', 'orbit-pro', 'aurora-white-pro'])(
    'routes %s to the independent home collection',
    (preset) => {
      expect(isBrandedHomePreset(preset)).toBe(true)
      expect(isStudioHomePreset(preset)).toBe(true)
    }
  )

  it('selects each of the three original homepage themes', () => {
    expect(isBrandedHomePreset('porcelain-rose')).toBe(true)
    expect(isBrandedHomePreset('nocturne-jade')).toBe(true)
    expect(isBrandedHomePreset('atelier-ink')).toBe(true)
    expect(isStudioHomePreset('atelier-ink')).toBe(false)
  })

  it('keeps Default and unrelated presets on the existing homepage', () => {
    expect(isBrandedHomePreset('default')).toBe(false)
    expect(isBrandedHomePreset('anthropic')).toBe(false)
    expect(isBrandedHomePreset('unknown')).toBe(false)
  })
})
