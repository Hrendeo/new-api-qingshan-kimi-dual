import axios, {
  type AxiosAdapter,
  type InternalAxiosRequestConfig,
} from 'axios'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'

import { api } from '@/lib/http-client'
import { useAuthStore, type AuthBundle } from '@/stores/auth-store'

const originalAdapter = api.defaults.adapter
const bundle: AuthBundle = {
  access_token: 'test-old-access',
  token_type: 'Bearer',
  access_expires_at: Math.floor(Date.now() / 1000) + 600,
  user: { id: 42, username: 'test-user', role: 1 },
  session: {
    sid: 'test-old-session',
    current: true,
    login_method: 'password',
    ip: '127.0.0.1',
    user_agent: 'test',
    created_at: 1,
    last_active_at: 1,
    expires_at: 9999999999,
  },
}

beforeEach(() => {
  window.history.replaceState(null, '', '/sign-in')
  useAuthStore.getState().auth.setBundle(bundle)
})

afterEach(() => {
  api.defaults.adapter = originalAdapter
  useAuthStore.getState().auth.reset('idle')
  window.history.replaceState(null, '', '/')
})

function rejectUnauthorized(config: InternalAxiosRequestConfig): never {
  throw new axios.AxiosError(
    'Unauthorized',
    'ERR_BAD_REQUEST',
    config,
    undefined,
    {
      status: 401,
      statusText: 'Unauthorized',
      data: {},
      headers: {},
      config,
    }
  )
}

describe('HTTP authentication response ownership', () => {
  it.each(['new-session', 'same-session-rotation'])(
    'a delayed rejected retry cannot clear a %s accepted after its request',
    async (change) => {
      const nextBundle: AuthBundle = {
        ...bundle,
        access_token: 'test-new-access',
        session: {
          ...bundle.session,
          sid:
            change === 'new-session' ? 'test-new-session' : bundle.session.sid,
        },
      }
      const adapter: AxiosAdapter = async (config) => {
        // The request has already captured the old Authorization header.
        useAuthStore.getState().auth.setBundle(nextBundle)
        return rejectUnauthorized(config)
      }
      api.defaults.adapter = adapter

      await expect(
        api.post(
          '/test/protected',
          {},
          { authRetry: true, skipErrorHandler: true }
        )
      ).rejects.toMatchObject({ response: { status: 401 } })

      expect(useAuthStore.getState().auth.accessToken).toBe(
        nextBundle.access_token
      )
      expect(useAuthStore.getState().auth.session?.sid).toBe(
        nextBundle.session.sid
      )
    }
  )

  it('a rejected retry for the current credentials still clears an invalid session', async () => {
    api.defaults.adapter = async (config) => rejectUnauthorized(config)

    await expect(
      api.post(
        '/test/protected',
        {},
        { authRetry: true, skipErrorHandler: true }
      )
    ).rejects.toMatchObject({ response: { status: 401 } })

    expect(useAuthStore.getState().auth.user).toBeNull()
    expect(useAuthStore.getState().auth.accessToken).toBeNull()
    expect(useAuthStore.getState().auth.session).toBeNull()
  })
})
