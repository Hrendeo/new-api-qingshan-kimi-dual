import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { DeferredHomeSection } from '../deferred-home-section'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}))

const pageProps = {
  isAuthenticated: false,
  canRegister: false,
  systemName: 'Example',
  logo: '',
}

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

describe('secondary homepage content', () => {
  it('keeps the first viewport usable without requesting secondary modules, then loads near the viewport only once', async () => {
    let intersect: IntersectionObserverCallback = () => {}
    const disconnect = vi.fn()
    vi.stubGlobal(
      'IntersectionObserver',
      class {
        constructor(callback: IntersectionObserverCallback) {
          intersect = callback
        }
        observe = vi.fn()
        disconnect = disconnect
      }
    )
    const load = vi
      .fn()
      .mockResolvedValue({ default: () => <h2>Secondary services</h2> })
    render(
      <>
        <h1>Ready to begin</h1>
        <DeferredHomeSection load={load} pageProps={pageProps} />
      </>
    )
    expect(
      screen.getByRole('heading', { name: 'Ready to begin' })
    ).toBeVisible()
    expect(load).not.toHaveBeenCalled()
    expect(screen.queryByText('Secondary services')).not.toBeInTheDocument()
    await act(async () => {
      intersect(
        [{ isIntersecting: true }] as IntersectionObserverEntry[],
        {} as IntersectionObserver
      )
    })
    expect(
      await screen.findByRole('heading', { name: 'Secondary services' })
    ).toBeVisible()
    expect(disconnect).toHaveBeenCalled()
    expect(load).toHaveBeenCalledTimes(1)
  })

  it('loads content in browsers without IntersectionObserver', async () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    const load = vi
      .fn()
      .mockResolvedValue({ default: () => <h2>Accessible content</h2> })
    render(<DeferredHomeSection load={load} pageProps={pageProps} />)
    expect(
      await screen.findByRole('heading', { name: 'Accessible content' })
    ).toBeVisible()
  })

  it('recovers a failed chunk request through its visible retry button', async () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    const load = vi
      .fn()
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce({ default: () => <h2>Recovered content</h2> })
    render(<DeferredHomeSection load={load} pageProps={pageProps} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Retry' }))
    expect(
      await screen.findByRole('heading', { name: 'Recovered content' })
    ).toBeVisible()
    await waitFor(() => expect(load).toHaveBeenCalledTimes(2))
  })
})
