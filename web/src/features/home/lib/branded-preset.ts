const BRANDED_PRESETS = new Set([
  'porcelain-rose',
  'nocturne-jade',
  'atelier-ink',
])

const STUDIO_PRESETS = new Set([
  'aurora-studio',
  'rose-cloud',
  'orbit-pro',
  'aurora-white-pro',
])

export function isBrandedHomePreset(preset: string): boolean {
  return BRANDED_PRESETS.has(preset) || STUDIO_PRESETS.has(preset)
}

export function isStudioHomePreset(preset: string): boolean {
  return STUDIO_PRESETS.has(preset)
}
