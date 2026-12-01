import {
  QueryClient,
  QueryClientProvider,
  focusManager,
  onlineManager,
} from '@tanstack/react-query'
import { act, cleanup, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { useStatus, useStatusSynchronization } from '@/hooks/use-status'
import { api } from '@/lib/http-client'
import { useSystemConfigStore } from '@/stores/system-config-store'

const originalAdapter = api.defaults.adapter
let client: QueryClient
let requests: number

beforeEach(() => {
  vi.useFakeTimers()
  requests = 0
  focusManager.setFocused(true)
  onlineManager.setOnline(true)
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  api.defaults.adapter = async (config) => {
    requests += 1
    return {
      status: 200,
      statusText: 'OK',
      headers: {},
      config,
      data: { success: true, data: { system_name: `Published ${requests}` } },
    }
  }
})

afterEach(() => {
  cleanup()
  client.clear()
  api.defaults.adapter = originalAdapter
  focusManager.setFocused(undefined)
  onlineManager.setOnline(true)
  vi.useRealTimers()
  localStorage.clear()
})

function Wrapper(props: { children: ReactNode }) {
  return (
    <QueryClientProvider client={client}>{props.children}</QueryClientProvider>
  )
}

describe('root status synchronization', () => {
  it('keeps one polling schedule with staggered page consumers and after they unmount', async () => {
    renderHook(() => useStatusSynchronization(), { wrapper: Wrapper })
    await act(() => vi.advanceTimersByTimeAsync(0))
    expect(requests).toBe(1)
    await act(() => vi.advanceTimersByTimeAsync(10_000))
    const page = renderHook(() => useStatus(), { wrapper: Wrapper })
    await act(() => vi.advanceTimersByTimeAsync(10_000))
    const widget = renderHook(() => useStatus(), { wrapper: Wrapper })
    await act(() => vi.advanceTimersByTimeAsync(25_000))
    expect(requests).toBe(2)
    page.unmount()
    widget.unmount()
    await act(() => vi.advanceTimersByTimeAsync(45_000))
    expect(requests).toBe(3)
    expect(useSystemConfigStore.getState().config.systemName).toBe(
      'Published 3'
    )
  })

  it('refreshes a still-fresh configuration on focus and reconnect without page consumers', async () => {
    renderHook(() => useStatusSynchronization(), { wrapper: Wrapper })
    await act(() => vi.advanceTimersByTimeAsync(0))
    expect(requests).toBe(1)
    await act(async () => {
      focusManager.setFocused(false)
      focusManager.setFocused(true)
    })
    await act(() => vi.advanceTimersByTimeAsync(0))
    expect(requests).toBe(2)
    await act(async () => {
      onlineManager.setOnline(false)
      onlineManager.setOnline(true)
    })
    await act(() => vi.advanceTimersByTimeAsync(0))
    expect(requests).toBe(3)
  })
})
