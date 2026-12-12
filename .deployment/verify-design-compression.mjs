import { readFileSync, writeFileSync, readdirSync, existsSync } from 'node:fs'
import { brotliDecompressSync, gunzipSync } from 'node:zlib'

const project = '/build'
const root = `${project}/web/dist-design`
const rows = JSON.parse(readFileSync(`${project}/.deployment/design-compression.json`, 'utf8'))
const seen = new Set()
for (const row of rows) {
  if (!/^\/static\/[A-Za-z0-9/_.-]+\.(js|css)$/.test(row.path) || row.path.includes('..')) throw Error(`Unsafe path ${row.path}`)
  if (seen.has(row.path)) throw Error(`Duplicate row ${row.path}`)
  seen.add(row.path)
  const path = root + row.path
  const raw = readFileSync(path)
  const br = readFileSync(path + '.br')
  const gzip = readFileSync(path + '.gz')
  if (raw.length !== row.raw || br.length !== row.br || gzip.length !== row.gzip) throw Error(`Size mismatch ${row.path}`)
  if (!brotliDecompressSync(br).equals(raw)) throw Error(`Brotli mismatch ${row.path}`)
  if (!gunzipSync(gzip).equals(raw)) throw Error(`Gzip mismatch ${row.path}`)
}
const emitted = readdirSync(root, { recursive: true }).filter(path => /\.(js|css)$/.test(path))
let historicalAssets = 0
for (const path of emitted) {
  if (seen.has('/' + path)) continue
  // Packaging retains previous hashes for already-open browser tabs.
  const raw = readFileSync(`${root}/${path}`)
  const previous = readFileSync(`${project}/web/dist-firstload/${path}`)
  if (!raw.equals(previous)) throw Error(`Untracked asset differs from historical build: ${path}`)
  if (existsSync(`${root}/${path}.br`) && !brotliDecompressSync(readFileSync(`${root}/${path}.br`)).equals(raw)) throw Error(`Historical Brotli mismatch ${path}`)
  if (existsSync(`${root}/${path}.gz`) && !gunzipSync(readFileSync(`${root}/${path}.gz`)).equals(raw)) throw Error(`Historical Gzip mismatch ${path}`)
  historicalAssets++
}
const design = JSON.parse(readFileSync(`${project}/.deployment/design-preload-report.json`, 'utf8'))
const oldAssets = JSON.parse(readFileSync(`${project}/.deployment/firstload-live-assets.json`, 'utf8'))
const oldHtml = readFileSync(`${project}/web/dist-firstload/index.html`, 'utf8')
const oldInitial = [...new Set([...oldHtml.matchAll(/(?:src|href)=["'](\/static\/[^"']+\.(?:js|css))["']/g)].map(match => match[1]))]
const oldHome = oldAssets.filter(path => !oldInitial.includes(path))
function totals(dist, paths) {
  return Object.fromEntries([['raw', ''], ['br', '.br'], ['gzip', '.gz']].map(([key, suffix]) => [
    key, paths.reduce((sum, path) => sum + readFileSync(`${project}/web/${dist}${path}${suffix}`).length, 0),
  ]))
}
const previous = { initial: totals('dist-firstload', oldInitial), home: totals('dist-firstload', oldHome) }
const current = { initial: totals('dist-design', design.initial), home: totals('dist-design', design.home) }
const delta = Object.fromEntries(['initial', 'home'].map(group => [group, Object.fromEntries(['raw', 'br', 'gzip'].map(format => [format, current[group][format] - previous[group][format]]))]))
const result = {
  compressed_assets_verified: rows.length,
  compressed_files_verified: rows.length * 2,
  historical_assets_verified: historicalAssets,
  emitted_js_css_files: emitted.length,
  all_roundtrips_match: true,
  previous,
  current,
  delta,
  initial_asset_count: design.initial.length,
  home_asset_count: design.home.length,
}
writeFileSync(`${project}/.deployment/design-verification.json`, JSON.stringify(result, null, 2) + '\n')
console.log(JSON.stringify(result, null, 2))
