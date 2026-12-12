import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { translation as chinese } from '@/i18n/locales/zh.json'
import { AuroraHome } from '../aurora-home'
import { OrbitHome } from '../orbit-home'
import { RoseCloudHome } from '../rose-cloud-home'
import { StudioActions, type StudioPageProps } from '../studio-shared'

const pageProps: StudioPageProps = {
  isAuthenticated: false,
  canRegister: false,
  systemName: 'Example Organisation',
  logo: '',
}
const translations = Object.fromEntries(
  Object.entries(chinese).filter(([key]) => key.startsWith('Studio home · '))
)
const english = Object.fromEntries(
  Object.keys(translations).map((key) => [
    key,
    key.replace('Studio home · ', ''),
  ])
)

async function renderWithRouter(element: React.ReactNode) {
  const i18n = createInstance()
  await i18n.init({
    lng: 'en',
    fallbackLng: 'en',
    resources: {
      en: { translation: english },
      zhCN: { translation: translations },
    },
  })
  const root = createRootRoute()
  const home = createRoute({
    getParentRoute: () => root,
    path: '/',
    component: () => element,
  })
  const pricing = createRoute({
    getParentRoute: () => root,
    path: '/pricing',
    component: () => <h1>Service catalogue</h1>,
  })
  const router = createRouter({
    routeTree: root.addChildren([home, pricing]),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  render(
    <I18nextProvider i18n={i18n}>
      <RouterProvider router={router} />
    </I18nextProvider>
  )
  await router.load()
  return { router, i18n }
}

beforeEach(() => {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('independent studio home navigation', () => {
  it.each([
    { name: 'Aurora', Page: AuroraHome },
    { name: 'Rose Cloud', Page: RoseCloudHome },
    { name: 'Orbit', Page: OrbitHome },
  ])(
    'hides registration and sends signed-out visitors to login in $name',
    async ({ Page }) => {
      await renderWithRouter(<Page {...pageProps} />)
      const loginLinks = await screen.findAllByRole('link', {
        name: 'Sign in to begin',
      })
      for (const link of loginLinks) {
        expect(link).toHaveAttribute('href', '/sign-in')
      }
      expect(
        screen.queryByRole('link', { name: 'Create your account' })
      ).not.toBeInTheDocument()
      expect(
        screen.getAllByText('Example Organisation').length
      ).toBeGreaterThan(0)
    }
  )

  it('shows registration only when enabled and gives authenticated visitors workspace links', async () => {
    await renderWithRouter(
      <StudioActions isAuthenticated={false} canRegister />
    )
    expect(
      await screen.findByRole('link', { name: 'Create your account' })
    ).toHaveAttribute('href', '/sign-up')
    cleanup()
    await renderWithRouter(<StudioActions isAuthenticated canRegister />)
    expect(
      await screen.findByRole('link', { name: 'Enter your workspace' })
    ).toHaveAttribute('href', '/dashboard')
    expect(
      screen.queryByRole('link', { name: 'Create your account' })
    ).not.toBeInTheDocument()
  })

  it('opens the existing pricing route using the service action', async () => {
    const user = userEvent.setup()
    const { router } = await renderWithRouter(<AuroraHome {...pageProps} />)
    await user.click(
      (await screen.findAllByRole('link', { name: 'Explore services' }))[0]
    )
    await waitFor(() => expect(router.state.location.pathname).toBe('/pricing'))
    expect(
      await screen.findByRole('heading', { name: 'Service catalogue' })
    ).toBeVisible()
  })

  it('updates the actual homepage labels when switching to Chinese', async () => {
    const { i18n } = await renderWithRouter(<RoseCloudHome {...pageProps} />)
    expect(await screen.findByRole('heading', { level: 1 })).toHaveTextContent(
      'Big ideas.'
    )
    await act(async () => {
      await i18n.changeLanguage('zhCN')
    })
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(
      '灵感很大。'
    )
    expect(
      screen.getAllByRole('link', { name: '登录，开始使用' })[0]
    ).toHaveAttribute('href', '/sign-in')
  })
})
