import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import i18next from 'i18next'
import { expect, it } from 'vitest'

import * as auth from '../auth/section-metadata'
import * as billing from '../billing/section-metadata'
import * as content from '../content/section-metadata'
import * as models from '../models/section-metadata'
import * as operations from '../operations/section-metadata'
import * as policy from '../request-policies/section-metadata'
import * as security from '../security/section-metadata'
import * as site from '../site/section-metadata'

const groups = [
  {
    name: 'auth',
    prefix: 'AUTH',
    getter: 'Auth',
    ids: auth.AUTH_SECTION_IDS,
    defaultId: auth.AUTH_DEFAULT_SECTION,
    registry: () => import('../auth/section-registry'),
    route: () =>
      import('@/routes/_authenticated/system-settings/auth/$section'),
  },
  {
    name: 'billing',
    prefix: 'BILLING',
    getter: 'Billing',
    ids: billing.BILLING_SECTION_IDS,
    defaultId: billing.BILLING_DEFAULT_SECTION,
    registry: () => import('../billing/section-registry'),
    route: () =>
      import('@/routes/_authenticated/system-settings/billing/$section'),
  },
  {
    name: 'content',
    prefix: 'CONTENT',
    getter: 'Content',
    ids: content.CONTENT_SECTION_IDS,
    defaultId: content.CONTENT_DEFAULT_SECTION,
    registry: () => import('../content/section-registry'),
    route: () =>
      import('@/routes/_authenticated/system-settings/content/$section'),
  },
  {
    name: 'models',
    prefix: 'MODELS',
    getter: 'Models',
    ids: models.MODELS_SECTION_IDS,
    defaultId: models.MODELS_DEFAULT_SECTION,
    registry: () => import('../models/section-registry'),
    route: () =>
      import('@/routes/_authenticated/system-settings/models/$section'),
  },
  {
    name: 'operations',
    prefix: 'OPERATIONS',
    getter: 'Operations',
    ids: operations.OPERATIONS_SECTION_IDS,
    defaultId: operations.OPERATIONS_DEFAULT_SECTION,
    registry: () => import('../operations/section-registry'),
    route: () =>
      import('@/routes/_authenticated/system-settings/operations/$section'),
  },
  {
    name: 'request-policies',
    prefix: 'POLICY',
    getter: 'Policy',
    ids: policy.POLICY_SECTION_IDS,
    defaultId: policy.POLICY_DEFAULT_SECTION,
    registry: () => import('../request-policies/section-registry'),
    route: () =>
      import('@/routes/_authenticated/system-settings/request-policies/$section'),
  },
  {
    name: 'security',
    prefix: 'SECURITY',
    getter: 'Security',
    ids: security.SECURITY_SECTION_IDS,
    defaultId: security.SECURITY_DEFAULT_SECTION,
    registry: () => import('../security/section-registry'),
    route: () =>
      import('@/routes/_authenticated/system-settings/security/$section'),
  },
  {
    name: 'site',
    prefix: 'SITE',
    getter: 'Site',
    ids: site.SITE_SECTION_IDS,
    defaultId: site.SITE_DEFAULT_SECTION,
    registry: () => import('../site/section-registry'),
    route: () =>
      import('@/routes/_authenticated/system-settings/site/$section'),
  },
]

it.each(groups)(
  '$name navigation and content retain the exact route metadata IDs',
  async (group) => {
    const registry = (await group.registry()) as Record<string, unknown>
    expect(registry[`${group.prefix}_SECTION_IDS`]).toBe(group.ids)
    expect(new Set(group.ids).size).toBe(group.ids.length)
    expect(group.ids).toContain(group.defaultId)
    const getNav = registry[`get${group.getter}SectionNavItems`] as (
      t: typeof i18next.t
    ) => { url: string }[]
    const getMeta = registry[`get${group.getter}SectionMeta`] as (
      id: string
    ) => { id: string; build: unknown }
    expect(getNav(i18next.t).map((item) => item.url)).toEqual(
      group.ids.map((id) => `/system-settings/${group.name}/${id}`)
    )
    for (const id of group.ids) {
      expect(getMeta(id).id).toBe(id)
      expect(getMeta(id).build).toBeTypeOf('function')
    }
  }
)

it.each(groups)(
  '$name route allows valid IDs and preserves its invalid-section redirect',
  async (group) => {
    const route = await group.route()
    const guard = route.Route.options.beforeLoad as (context: {
      params: { section: string }
    }) => unknown
    for (const id of group.ids) {
      expect(guard({ params: { section: id } })).toBeUndefined()
    }
    let redirect: unknown
    try {
      guard({ params: { section: 'not-a-section' } })
    } catch (error) {
      redirect = error
    }
    expect(redirect).toMatchObject({
      options: {
        to: `/system-settings/${group.name}/$section`,
        params: { section: group.defaultId },
      },
    })
  }
)

it.each(groups)(
  '$name eager route metadata has no page or component imports',
  (group) => {
    const metadata = readFileSync(
      resolve(
        process.cwd(),
        `src/features/system-settings/${group.name}/section-metadata.ts`
      ),
      'utf8'
    )
    expect(metadata).not.toMatch(/^import(?! type)\s/m)
    const route = readFileSync(
      resolve(
        process.cwd(),
        `src/routes/_authenticated/system-settings/${group.name}/$section.tsx`
      ),
      'utf8'
    )
    expect(route).toContain(`/system-settings/${group.name}/section-metadata`)
    expect(route).not.toContain(
      `/system-settings/${group.name}/section-registry`
    )
  }
)

it('preserves the legacy monitoring and sensitive-words redirects', async () => {
  for (const [group, section, destination] of [
    [groups[4], 'monitoring', '/system-settings/request-policies/$section'],
    [groups[5], 'filtering', '/request-processing'],
    [groups[6], 'sensitive-words', '/request-processing'],
  ] as const) {
    const route = await group.route()
    const guard = route.Route.options.beforeLoad as (context: {
      params: { section: string }
    }) => unknown
    let redirect: unknown
    try {
      guard({ params: { section } })
    } catch (error) {
      redirect = error
    }
    expect(redirect).toMatchObject({
      options: { to: destination, replace: true },
    })
  }
})
