import { QueryClientProvider, type QueryClient } from '@tanstack/react-query'
import { cleanup, renderHook, waitFor } from '@testing-library/react'
import axios from 'axios'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'

import { useStatus } from '@/hooks/use-status'
import { api } from '@/lib/http-client'
import { createAppQueryClient } from '@/lib/query-client'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useSystemConfigStore } from '@/stores/system-config-store'

const originalAdapter = api.defaults.adapter
let responseStatus = 200
let navigations: string[] = []
let client: QueryClient

beforeEach(() => {
  responseStatus = 200
  navigations = []
  client = createAppQueryClient(() => navigations.push('/500'))
  client.setDefaultOptions({ queries: { retry: false } })
  api.defaults.adapter = async (config) => {
    if (responseStatus === 200) {
      return {
        status: 200,
        statusText: 'OK',
        headers: {},
        config,
        data: { success: true, data: { system_name: 'Published site' } },
      }
    }
    throw new axios.AxiosError(
      'Unavailable',
      'ERR_BAD_RESPONSE',
      config,
      undefined,
      {
        status: responseStatus,
        statusText: 'Unavailable',
        headers: {},
        config,
        data: {},
      }
    )
  }
})

afterEach(() => {
  cleanup()
  client.clear()
  api.defaults.adapter = originalAdapter
  localStorage.clear()
})

function Wrapper(props: { children: ReactNode }) {
  return (
    <QueryClientProvider client={client}>{props.children}</QueryClientProvider>
  )
}

describe('background status failures', () => {
  it('retains the last published configuration and current page when a status refetch returns 500', async () => {
    const hook = renderHook(() => useStatus(), { wrapper: Wrapper })
    await waitFor(() =>
      expect(hook.result.current.status?.system_name).toBe('Published site')
    )
    responseStatus = 500
    await client.invalidateQueries({ queryKey: STATUS_QUERY_KEY })
    await waitFor(() => expect(hook.result.current.error).toBeTruthy())
    expect(hook.result.current.status?.system_name).toBe('Published site')
    expect(useSystemConfigStore.getState().config.systemName).toBe(
      'Published site'
    )
    expect(navigations).toEqual([])
  })

  it('keeps normal query 500 handling for failures outside the status synchronization', async () => {
    responseStatus = 500
    await expect(
      client.fetchQuery({
        queryKey: ['ordinary-page'],
        queryFn: () => api.get('/test/ordinary-page'),
        meta: { errorToast: false },
      })
    ).rejects.toMatchObject({ response: { status: 500 } })
    expect(navigations).toEqual(['/500'])
  })
})
