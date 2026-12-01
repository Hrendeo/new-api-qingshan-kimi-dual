import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from '@tanstack/react-router'
import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import { useState } from 'react'
import { afterEach, expect, it, vi } from 'vitest'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

import { StudioAuthLayout, type StudioAuthPreset } from '../studio-auth-layout'

const { mockStatus } = vi.hoisted(() => ({
  mockStatus: vi.fn(
    (): {
      status: {
        register_enabled?: boolean
        self_use_mode_enabled?: boolean
      }
    } => ({
      status: { register_enabled: true },
    })
  ),
}))

vi.mock('@/hooks/use-status', () => ({ useStatus: mockStatus }))

function renderLayout(
  component: () => React.ReactNode,
  initialEntry: '/sign-in' | '/sign-up' = '/sign-in'
) {
  const root = createRootRoute({ component: Outlet })
  const login = createRoute({
    getParentRoute: () => root,
    path: '/sign-in',
    component,
  })
  const signUp = createRoute({
    getParentRoute: () => root,
    path: '/sign-up',
    component,
  })
  const home = createRoute({
    getParentRoute: () => root,
    path: '/',
    component: () => <h1>Home destination</h1>,
  })
  const router = createRouter({
    routeTree: root.addChildren([login, signUp, home]),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
  })
  return render(<RouterProvider router={router} />)
}

afterEach(async () => {
  await i18next.changeLanguage('en')
})

it('shows the animated account switch only when registration is available', async () => {
  renderLayout(
    () => (
      <StudioAuthLayout
        preset='aurora-white-pro'
        systemName='Example site'
        loading={false}
      >
        <h2>Account form</h2>
        <p>
          Don't have <a href='/sign-up'>an account?</a>
        </p>
        <form aria-label='Account form'>
          <Input aria-label='Username' />
        </form>
      </StudioAuthLayout>
    ),
    '/sign-in'
  )

  const switchNav = await screen.findByRole('navigation', { name: 'Account' })
  expect(switchNav).toHaveAttribute('data-register', 'false')
  expect(screen.getByRole('link', { name: 'Sign in' })).toHaveAttribute(
    'aria-current',
    'page'
  )
  await userEvent
    .setup()
    .click(screen.getByRole('link', { name: 'Create an account' }))
  expect(
    await screen.findByRole('heading', { name: 'Account form' })
  ).toBeVisible()
  expect(screen.getByRole('navigation', { name: 'Account' })).toHaveAttribute(
    'data-register',
    'true'
  )
})

it('hides the registration switch for self-use or disabled registration', async () => {
  mockStatus.mockReturnValueOnce({
    status: { register_enabled: true, self_use_mode_enabled: true },
  })
  renderLayout(() => (
    <StudioAuthLayout
      preset='aurora-white-pro'
      systemName='Example site'
      loading={false}
    >
      <p>Sign-in form</p>
    </StudioAuthLayout>
  ))
  expect(await screen.findByText('Sign-in form')).toBeVisible()
  expect(
    screen.queryByRole('navigation', { name: 'Account' })
  ).not.toBeInTheDocument()

  mockStatus.mockReturnValueOnce({ status: { register_enabled: false } })
  renderLayout(() => (
    <StudioAuthLayout
      preset='aurora-white-pro'
      systemName='Example site'
      loading={false}
    >
      <p>Registration is closed</p>
    </StudioAuthLayout>
  ))
  expect(await screen.findByText('Registration is closed')).toBeVisible()
  expect(
    screen.queryByRole('navigation', { name: 'Account' })
  ).not.toBeInTheDocument()
})

it('preserves typed fields, validation messages and disabled submit when the visual theme changes', async () => {
  function Harness() {
    const [preset, setPreset] = useState<StudioAuthPreset>('aurora-studio')
    return (
      <>
        <Button onClick={() => setPreset('rose-cloud')}>
          Peach appearance
        </Button>
        <Button onClick={() => setPreset('orbit-pro')}>Orbit appearance</Button>
        <StudioAuthLayout
          preset={preset}
          systemName='Example site'
          loading={false}
        >
          <form aria-label='Sign in'>
            <label htmlFor='account'>Account</label>
            <Input
              id='account'
              aria-invalid='true'
              aria-describedby='account-error'
            />
            <p id='account-error' role='alert'>
              Use a complete email address
            </p>
            <Button type='submit' disabled>
              Continue
            </Button>
          </form>
        </StudioAuthLayout>
      </>
    )
  }
  renderLayout(Harness)
  const field = await screen.findByRole('textbox', { name: 'Account' })
  const user = userEvent.setup()
  await user.type(field, 'person@')
  for (const button of ['Peach appearance', 'Orbit appearance']) {
    await user.click(screen.getByRole('button', { name: button }))
    expect(screen.getByRole('textbox', { name: 'Account' })).toHaveValue(
      'person@'
    )
    expect(screen.getByRole('textbox', { name: 'Account' })).toBeInvalid()
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Use a complete email address'
    )
    expect(screen.getByRole('button', { name: 'Continue' })).toBeDisabled()
    expect(screen.getAllByRole('form')).toHaveLength(1)
  }
})

it('keeps form keyboard submission available inside the new layout', async () => {
  const submit = vi.fn((event: React.FormEvent) => event.preventDefault())
  renderLayout(() => (
    <StudioAuthLayout
      preset='aurora-studio'
      systemName='Example site'
      loading={false}
    >
      <form onSubmit={submit}>
        <label htmlFor='account'>Account</label>
        <Input id='account' />
        <Button type='submit'>Continue</Button>
      </form>
    </StudioAuthLayout>
  ))
  const user = userEvent.setup()
  await user.click(await screen.findByRole('textbox', { name: 'Account' }))
  await user.type(
    screen.getByRole('textbox', { name: 'Account' }),
    'person@example.test'
  )
  await user.tab()
  expect(screen.getByRole('button', { name: 'Continue' })).toHaveFocus()
  await user.keyboard('{Enter}')
  expect(submit).toHaveBeenCalledTimes(1)
})

it('uses the configured site name and routes the brand link back to the existing homepage', async () => {
  renderLayout(() => (
    <StudioAuthLayout
      preset='orbit-pro'
      systemName='A long custom site name'
      loading={false}
    >
      <p>Existing form</p>
    </StudioAuthLayout>
  ))
  const user = userEvent.setup()
  const brand = await screen.findByRole('link', {
    name: 'A long custom site name',
  })
  expect(brand).toHaveAttribute('href', '/')
  expect(screen.queryByRole('img')).not.toBeInTheDocument()
  await user.click(brand)
  expect(
    await screen.findByRole('heading', { name: 'Home destination' })
  ).toBeVisible()
})

it('updates the editorial copy when the language changes without replacing the supplied form', async () => {
  i18next.addResourceBundle(
    'zh',
    'translation',
    { 'A space of your own': '属于你的空间' },
    true,
    true
  )
  renderLayout(() => (
    <StudioAuthLayout
      preset='rose-cloud'
      systemName='Example site'
      loading={false}
    >
      <label>
        Account
        <Input />
      </label>
    </StudioAuthLayout>
  ))
  const input = await screen.findByRole('textbox', { name: 'Account' })
  await userEvent.setup().type(input, 'unchanged')
  await act(async () => {
    await i18next.changeLanguage('zh')
  })
  expect(screen.getByText('属于你的空间')).toBeVisible()
  expect(screen.getByRole('textbox', { name: 'Account' })).toHaveValue(
    'unchanged'
  )
})

it('keeps the form available while site branding is still loading', async () => {
  renderLayout(() => (
    <StudioAuthLayout preset='rose-cloud' systemName='Pending brand' loading>
      <Button>Existing action</Button>
    </StudioAuthLayout>
  ))
  expect(
    await screen.findByRole('button', { name: 'Existing action' })
  ).toBeEnabled()
  expect(screen.queryByText('Pending brand')).not.toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Back to home' })).toHaveAttribute(
    'href',
    '/'
  )
})

it.each([
  [undefined, '/brand/login-mark.svg'],
  ['', '/brand/login-mark.svg'],
  [
    'https://cdn.pixinvent.com/pi-assets/vuexy/admin-template/logo/logo.svg',
    '/brand/login-mark.svg',
  ],
  [
    'https://example.test/custom-brand.svg',
    'https://example.test/custom-brand.svg',
  ],
])(
  'uses configured logo %s with the local asset only for the original or missing logo',
  async (logo, expected) => {
    const view = renderLayout(() => (
      <StudioAuthLayout
        preset='aurora-studio'
        systemName='Configured brand'
        logo={logo}
        loading={false}
      >
        <p>Existing form</p>
      </StudioAuthLayout>
    ))
    await screen.findByRole('link', { name: 'Configured brand' })
    const images = view.container.querySelectorAll('img')
    expect(images).toHaveLength(2)
    for (const image of images) {
      expect(image).toHaveAttribute('src', expected)
    }
  }
)

it('follows a changed administrator logo without resetting the login form', async () => {
  function Harness() {
    const [logo, setLogo] = useState('/initial-brand.svg')
    return (
      <>
        <Button onClick={() => setLogo('/updated-brand.svg')}>
          Update brand
        </Button>
        <StudioAuthLayout
          preset='rose-cloud'
          systemName='Configured brand'
          logo={logo}
          loading={false}
        >
          <label>
            Account
            <Input />
          </label>
        </StudioAuthLayout>
      </>
    )
  }
  const view = renderLayout(Harness)
  const field = await screen.findByRole('textbox', { name: 'Account' })
  const user = userEvent.setup()
  await user.type(field, 'person@example.test')
  await user.click(screen.getByRole('button', { name: 'Update brand' }))
  for (const image of view.container.querySelectorAll('img')) {
    expect(image).toHaveAttribute('src', '/updated-brand.svg')
  }
  expect(field).toHaveValue('person@example.test')
})
