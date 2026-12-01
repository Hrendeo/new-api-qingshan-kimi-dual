import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import axios from 'axios'
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { afterAll, afterEach, describe, expect, it } from 'vitest'

import { useAuthStore } from '@/stores/auth-store'

const originalAdapter = axios.defaults.adapter
let responseStatus = 429
const requestedPaths: string[] = []
axios.defaults.adapter = async (config) => {
  requestedPaths.push(config.url ?? '')
  if (responseStatus === 200) {
    return {
      status: 200,
      statusText: 'OK',
      headers: {},
      config,
      data: {
        success: true,
        data: {
          access_token: 'test-recovered-access',
          token_type: 'Bearer',
          access_expires_at: Math.floor(Date.now() / 1000) + 600,
          user: { id: 42, username: 'test-user', role: 1 },
          session: {
            sid: 'test-session',
            current: true,
            login_method: 'password',
            ip: '127.0.0.1',
            user_agent: 'test',
            created_at: 1,
            last_active_at: 1,
            expires_at: 9999999999,
          },
        },
      },
    }
  }
  throw new axios.AxiosError(
    'Test server response',
    'ERR_BAD_REQUEST',
    config,
    undefined,
    {
      status: responseStatus,
      statusText: 'Test response',
      data: {},
      headers: {},
      config,
    }
  )
}
// Configure only the external HTTP transport before the real auth client loads.
const { requireRouteAuthentication } = await import('@/lib/auth-route')
const { SessionCheckError } =
  await import('@/features/auth/components/session-check-error')

afterEach(() => {
  cleanup()
  requestedPaths.length = 0
  useAuthStore.getState().auth.reset('idle')
})
afterAll(() => {
  axios.defaults.adapter = originalAdapter
})

function createGuardRouter() {
  const root = createRootRoute()
  const dashboard = createRoute({
    getParentRoute: () => root,
    path: '/dashboard',
    beforeLoad: ({ location }) => requireRouteAuthentication(location.href),
    component: () => <h1>Private workspace</h1>,
    errorComponent: SessionCheckError,
  })
  const signIn = createRoute({
    getParentRoute: () => root,
    path: '/sign-in',
    component: () => <h1>Sign in</h1>,
  })
  return createRouter({
    routeTree: root.addChildren([dashboard, signIn]),
    history: createMemoryHistory({ initialEntries: ['/dashboard'] }),
  })
}

describe('protected route authentication verdicts', () => {
  it.each([429, 503])(
    'keeps the protected URL and fails closed on refresh %s instead of redirecting to login',
    async (status) => {
      responseStatus = status
      useAuthStore.getState().auth.reset('idle')
      const router = createGuardRouter()

      await router.load()

      expect(router.state.location.pathname).toBe('/dashboard')
      const failedMatch = router.state.matches.find(
        (match) => match.status === 'error'
      )
      expect(failedMatch?.error).toMatchObject({
        name: 'SessionCheckUnavailableError',
        status,
      })
      expect(requestedPaths).toEqual(['/api/user/auth/refresh'])
      expect(useAuthStore.getState().auth.bootstrapState).toBe('idle')
    }
  )

  it('still redirects to sign-in when the server explicitly rejects the refresh session', async () => {
    responseStatus = 401
    useAuthStore.getState().auth.reset('idle')
    const router = createGuardRouter()

    await router.load()

    expect(router.state.location.pathname).toBe('/sign-in')
    expect(requestedPaths).toEqual(['/api/user/auth/refresh'])
    expect(useAuthStore.getState().auth.user).toBeNull()
  })
  it('recovers the protected page through Retry once refresh becomes available', async () => {
    responseStatus = 429
    useAuthStore.getState().auth.reset('idle')
    const router = createGuardRouter()
    const i18n = createInstance()
    await i18n.init({ lng: 'en', resources: { en: { translation: {} } } })
    const user = userEvent.setup()
    render(
      <I18nextProvider i18n={i18n}>
        <RouterProvider router={router} />
      </I18nextProvider>
    )

    expect(
      await screen.findByRole('heading', {
        name: 'Unable to verify your session. Please retry shortly.',
      })
    ).toBeVisible()
    expect(screen.queryByText(/GitHub/)).not.toBeInTheDocument()
    responseStatus = 200
    await user.click(screen.getByRole('button', { name: 'Retry' }))

    expect(
      await screen.findByRole('heading', { name: 'Private workspace' })
    ).toBeVisible()
    expect(router.state.location.pathname).toBe('/dashboard')
    expect(requestedPaths).toEqual([
      '/api/user/auth/refresh',
      '/api/user/auth/refresh',
    ])
  })
})
