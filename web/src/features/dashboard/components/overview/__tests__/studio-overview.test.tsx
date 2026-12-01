/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { StudioOverview } from '../studio-overview'

const { visibility } = vi.hoisted(() => ({
  visibility: {
    apiInfo: true,
    announcements: false,
    faq: false,
    uptimeKuma: false,
  },
}))
vi.mock('@tanstack/react-router', () => ({
  Link: ({
    to,
    children,
    ...props
  }: React.ComponentProps<'a'> & { to: string }) => (
    <a href={to} {...props}>
      {children}
    </a>
  ),
}))
vi.mock('@/components/layout', () => ({
  SectionPageLayout: Object.assign(
    ({ children }: React.PropsWithChildren) => <div>{children}</div>,
    {
      Title: ({ children }: React.PropsWithChildren) => <h1>{children}</h1>,
      Content: ({ children }: React.PropsWithChildren) => <div>{children}</div>,
    }
  ),
}))
vi.mock('../../../hooks/use-status-data', () => ({
  useDashboardContentVisibility: () => visibility,
}))
vi.mock('../summary-cards', () => ({
  SummaryCards: () => <p>Actual account summary</p>,
}))
vi.mock('../performance-health-panel', () => ({
  PerformanceHealthPanel: () => <p>Admin health metrics</p>,
}))
vi.mock('../api-info-panel', () => ({
  ApiInfoPanel: () => <p>API endpoint panel</p>,
}))
vi.mock('../announcements-panel', () => ({
  AnnouncementsPanel: () => <p>Announcements panel</p>,
}))
vi.mock('../faq-panel', () => ({ FAQPanel: () => <p>FAQ panel</p> }))
vi.mock('../uptime-panel', () => ({ UptimePanel: () => <p>Uptime panel</p> }))

beforeEach(() => {
  useAuthStore.getState().auth.setUser({ id: 1, username: 'member', role: 1 })
  useSystemConfigStore.getState().setConfig({ systemName: 'Configured brand' })
})
afterEach(() => {
  cleanup()
  useAuthStore.setState(useAuthStore.getInitialState(), true)
  useSystemConfigStore.setState(useSystemConfigStore.getInitialState(), true)
  localStorage.clear()
})

describe('studio dashboard permissions and real navigation', () => {
  it.each(['aurora-studio', 'aurora-white-pro', 'rose-cloud', 'orbit-pro'] as const)(
    'keeps member routes and configured panels in %s',
    (preset) => {
      render(<StudioOverview preset={preset} />)
      expect(screen.getByText('Configured brand')).toBeVisible()
      expect(screen.getByRole('button', { name: 'API Keys' })).toHaveAttribute(
        'href',
        '/keys'
      )
      expect(
        screen.getByRole('button', { name: 'Usage Logs' })
      ).toHaveAttribute('href', '/usage-logs')
      expect(screen.getByRole('button', { name: 'Wallet' })).toHaveAttribute(
        'href',
        '/wallet'
      )
      expect(
        screen.queryByRole('button', { name: 'Channels' })
      ).not.toBeInTheDocument()
      expect(screen.queryByText('Admin health metrics')).not.toBeInTheDocument()
      expect(screen.getByText('API endpoint panel')).toBeVisible()
      expect(screen.queryByText('Announcements panel')).not.toBeInTheDocument()
      expect(screen.queryByText('FAQ panel')).not.toBeInTheDocument()
      expect(screen.queryByText('Uptime panel')).not.toBeInTheDocument()
    }
  )

  it('keeps administrator tools available', () => {
    useAuthStore.getState().auth.setUser({ id: 1, username: 'admin', role: 10 })
    render(<StudioOverview preset='orbit-pro' />)
    expect(screen.getByRole('button', { name: 'Channels' })).toHaveAttribute(
      'href',
      '/channels'
    )
    expect(screen.getByText('Admin health metrics')).toBeVisible()
    expect(
      screen.getByRole('button', { name: 'Open Playground' })
    ).toHaveAttribute('href', '/playground')
  })
})
