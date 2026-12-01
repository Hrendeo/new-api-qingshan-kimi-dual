import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { afterEach, expect, it, vi } from 'vitest'

import { takePublicBoot } from '../public-boot'

const html = readFileSync(
  resolve(import.meta.dirname, '../../../index.html'),
  'utf8'
)
const template = new DOMParser().parseFromString(html, 'text/html')

function open(path: string) {
  window.history.replaceState(null, '', path)
  document.body.innerHTML = template.body.innerHTML
  const script = document.body.querySelector('script')?.textContent
  if (!script) throw new Error('Missing startup script')
  new Function(script)()
  return document.querySelector('[role="status"]')
}

afterEach(() => {
  delete window.newApiPublicBoot
  document.body.replaceChildren()
  window.history.replaceState(null, '', '/')
  localStorage.clear()
  vi.unstubAllGlobals()
})

it('opens the shared home requests once while the loading status remains independent of either response', async () => {
  const payload = { success: true, data: '' }
  const fetch = vi
    .fn()
    .mockResolvedValue({ ok: true, json: async () => payload })
  vi.stubGlobal('fetch', fetch)
  const status = open('/')
  expect(status).toHaveTextContent('正在打开页面…')
  expect(
    document.querySelector('#boot-screen img, #boot-screen a, #boot-screen h1')
  ).toBeNull()
  expect(fetch.mock.calls.map(([path]) => path)).toEqual([
    '/api/status',
    '/api/home_page_content',
  ])
  expect(await takePublicBoot('home')).toEqual(payload)
  expect(await takePublicBoot('status')).toEqual(payload)
  expect(takePublicBoot('home')).toBeUndefined()
})

it('uses the explicit language on a direct visit to sign-in without loading homepage data', () => {
  const fetch = vi.fn()
  vi.stubGlobal('fetch', fetch)
  localStorage.setItem(
    'status',
    JSON.stringify({ site_theme_config: JSON.stringify({ language: 'zhCN' }) })
  )
  localStorage.setItem('newapi:language:explicit', '1')
  localStorage.setItem('i18nextLng', 'en-US')
  expect(open('/sign-in')).toHaveTextContent('Opening page…')
  expect(fetch).not.toHaveBeenCalled()
})
