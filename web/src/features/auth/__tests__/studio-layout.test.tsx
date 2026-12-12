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

function renderLayout(component: () => React.ReactNode) {
  const root = createRootRoute({ component: Outlet })
  const login = createRoute({
    getParentRoute: () => root,
    path: '/sign-in',
    component,
  })
  const home = createRoute({
    getParentRoute: () => root,
    path: '/',
    component: () => <h1>Home destination</h1>,
  })
  const router = createRouter({
    routeTree: root.addChildren([login, home]),
    history: createMemoryHistory({ initialEntries: ['/sign-in'] }),
  })
  return render(<RouterProvider router={router} />)
}

afterEach(async () => {
  await i18next.changeLanguage('en')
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
