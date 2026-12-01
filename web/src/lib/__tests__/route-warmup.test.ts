import type { RegisteredRouter } from '@tanstack/react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { warmCommonRouteChunks } from '../route-warmup'

describe('warmCommonRouteChunks', () => {
  afterEach(() => {
    Reflect.deleteProperty(navigator, 'connection')
    Reflect.deleteProperty(window, 'requestIdleCallback')
  })

  it.each([
    ['/', false, ['sign-in']],
    ['/', true, ['authenticated-layout', 'dashboard']],
    ['/sign-in', false, ['authenticated-layout', 'dashboard']],
  ] as const)(
    'warms the next route code from %s (authenticated=%s)',
    async (pathname, authenticated, expected) => {
      const idleCallbacks: Array<() => void> = []
      Object.defineProperty(window, 'requestIdleCallback', {
        configurable: true,
        value: (callback: () => void) => {
          idleCallbacks.push(callback)
          return idleCallbacks.length
        },
      })

      const signInRoute = { id: 'sign-in' }
      const layoutRoute = { id: 'authenticated-layout' }
      const dashboardRoute = { id: 'dashboard' }
      const router = {
        routesById: {
          '/(auth)/sign-in': signInRoute,
          '/_authenticated': layoutRoute,
          '/_authenticated/dashboard/$section': dashboardRoute,
        },
        loadRouteChunk: vi.fn(),
      } as unknown as RegisteredRouter

      warmCommonRouteChunks(router, pathname, authenticated)

      expect(idleCallbacks).toHaveLength(1)
      expect(router.loadRouteChunk).not.toHaveBeenCalled()

      idleCallbacks[0]()

      await vi.waitFor(() =>
        expect(router.loadRouteChunk).toHaveBeenCalledTimes(expected.length)
      )
      expect(
        vi.mocked(router.loadRouteChunk).mock.calls.map(([route]) => route.id)
      ).toEqual(expected)
    }
  )

  it('does not warm route chunks when data saver is enabled', () => {
    const requestIdleCallback = vi.fn()
    Object.defineProperty(window, 'requestIdleCallback', {
      configurable: true,
      value: requestIdleCallback,
    })
    Object.defineProperty(navigator, 'connection', {
      configurable: true,
      value: { saveData: true },
    })
    const router = { loadRouteChunk: vi.fn() } as unknown as RegisteredRouter

    warmCommonRouteChunks(router, '/', false)

    expect(requestIdleCallback).not.toHaveBeenCalled()
    expect(router.loadRouteChunk).not.toHaveBeenCalled()
  })

  it('does not warm route chunks on a 2g connection', () => {
    const requestIdleCallback = vi.fn()
    Object.defineProperty(window, 'requestIdleCallback', {
      configurable: true,
      value: requestIdleCallback,
    })
    Object.defineProperty(navigator, 'connection', {
      configurable: true,
      value: { effectiveType: '2g' },
    })
    const router = { loadRouteChunk: vi.fn() } as unknown as RegisteredRouter

    warmCommonRouteChunks(router, '/', false)

    expect(requestIdleCallback).not.toHaveBeenCalled()
    expect(router.loadRouteChunk).not.toHaveBeenCalled()
  })
})
