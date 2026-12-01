import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'

import { AuroraPosters } from '../aurora-pro-posters'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}))

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it('reveals the carousel only after every poster settles and offers controls after an image error', async () => {
  const observers: IntersectionObserverCallback[] = []
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      constructor(cb: IntersectionObserverCallback) {
        observers.push(cb)
      }
      observe = vi.fn()
      disconnect = vi.fn()
    }
  )
  const pending: EventTarget[] = []
  let finishDecode: () => void = () => {}
  vi.stubGlobal(
    'Image',
    class extends EventTarget {
      set src(_url: string) {
        pending.push(this)
      }
      decode() {
        return new Promise<void>((resolve) => {
          finishDecode = resolve
        })
      }
    }
  )
  render(<AuroraPosters models={['A', 'B', 'C']} />)
  expect(pending).toHaveLength(0)
  await act(async () => {
    for (const cb of observers) {
      cb(
        [{ isIntersecting: true }] as IntersectionObserverEntry[],
        {} as IntersectionObserver
      )
    }
  })
  expect(pending).toHaveLength(2)
  await act(async () => {
    pending[0].dispatchEvent(new Event('error'))
    pending[1].dispatchEvent(new Event('load'))
    finishDecode()
  })
  expect(pending).toHaveLength(3)
  expect(screen.queryByRole('img')).toBeNull()
  expect(screen.queryByRole('button', { name: 'Next' })).toBeNull()
  await act(async () => {
    pending[2].dispatchEvent(new Event('load'))
  })
  expect(screen.queryByRole('img')).toBeNull()
  await act(async () => {
    finishDecode()
  })
  expect(screen.getByRole('img', { name: 'A' })).toHaveTextContent('A')
  fireEvent.click(screen.getByRole('button', { name: 'Next' }))
  expect(screen.getByRole('img', { name: 'B' })).toHaveAttribute(
    'src',
    '/themes/aurora-white-pro/poster-2.webp?v=q60'
  )
})
