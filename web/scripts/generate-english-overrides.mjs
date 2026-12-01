import { readFileSync, writeFileSync } from 'node:fs'

const english = JSON.parse(
  readFileSync(new URL('../src/i18n/locales/en.json', import.meta.url), 'utf8')
).translation
const chinese = JSON.parse(
  readFileSync(new URL('../src/i18n/locales/zh.json', import.meta.url), 'utf8')
).translation
// Keep all nonidentity English values and any keys not present in Chinese.
const overrides = Object.fromEntries(
  Object.entries(english).filter(
    ([key, value]) => key !== value || !(key in chinese)
  )
)
writeFileSync(
  new URL('../src/i18n/locales/en-overrides.json', import.meta.url),
  `${JSON.stringify(overrides, null, 2)}\n`
)
