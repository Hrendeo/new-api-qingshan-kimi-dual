import { defineConfig, mergeRsbuildConfig } from '@rsbuild/core'

import baseConfig from './rsbuild.config'

export default defineConfig(async (context) => {
  const config =
    typeof baseConfig === 'function'
      ? await baseConfig(context)
      : await baseConfig
  return mergeRsbuildConfig(config, {
    output: { distPath: { root: 'dist-bilingual' } },
  })
})
