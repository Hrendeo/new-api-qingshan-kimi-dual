const BRANDED_PRESETS = new Set([
  'porcelain-rose',
  'nocturne-jade',
  'atelier-ink',
])

export function isBrandedHomePreset(preset: string): boolean {
  return BRANDED_PRESETS.has(preset) || isStudioHomePreset(preset)
}

export function isStudioHomePreset(preset: string): boolean {
  return (
    preset === 'aurora-studio' ||
    preset === 'rose-cloud' ||
    preset === 'aurora-white-pro' ||
    preset === 'orbit-pro'
  )
}
