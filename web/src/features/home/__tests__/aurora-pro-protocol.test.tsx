import { act, cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'

import { AuroraProtocolDemo } from '../aurora-pro-protocol'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it('starts the routing demo only when approaching it and keeps it mounted afterwards', () => {
  let notify: IntersectionObserverCallback
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      constructor(callback: IntersectionObserverCallback) {
        notify = callback
      }
      observe = vi.fn()
      disconnect = vi.fn()
    }
  )
  render(<AuroraProtocolDemo />)
  const frame = screen.getByTitle('请求路由演示')
  expect(frame).not.toHaveAttribute('src')
  for (const isIntersecting of [true, false]) {
    act(() =>
      notify(
        [{ isIntersecting }] as IntersectionObserverEntry[],
        {} as IntersectionObserver
      )
    )
    expect(frame).toHaveAttribute(
      'src',
      '/themes/aurora-white-pro/routing-demo.html'
    )
  }
})
