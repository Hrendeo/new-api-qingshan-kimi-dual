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
import { Wallet } from 'lucide-react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { StudioSummary } from '../studio-summary'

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
vi.mock('../../models/model-charts', () => ({
  ModelCharts: (props: { data: { quota?: number }[] }) => (
    <div>Chart quota: {props.data[0]?.quota}</div>
  ),
}))

afterEach(cleanup)

const sample = {
  items: [
    {
      key: 'todayUsage',
      title: 'Last 24h usage',
      value: '$2.00',
      desc: 'Actual usage',
      icon: Wallet,
      tone: 'accent-1' as const,
    },
  ],
  balance: '$8.00',
  remainingShare: 0.8,
  recentUsage: '$2.00',
  runway: '4 days',
  health: 'Healthy',
  data: [{ quota: 1000000, created_at: 1 }],
  loading: false,
  error: false,
}

describe('studio accounting displays', () => {
  it.each(['aurora-studio', 'rose-cloud', 'orbit-pro'] as const)(
    'preserves real balances and chart data in %s',
    async (preset) => {
      render(<StudioSummary {...sample} preset={preset} />)
      expect(screen.getByText('$8.00')).toBeVisible()
      expect(screen.getByText('80%')).toBeVisible()
      expect(await screen.findByText('Chart quota: 1000000')).toBeVisible()
      expect(
        screen.getByRole('button', { name: 'Manage balance' })
      ).toHaveAttribute('href', '/wallet')
    }
  )
  it('does not manufacture a balance proportion when no balance or usage exists', () => {
    render(
      <StudioSummary {...sample} preset='aurora-studio' remainingShare={null} />
    )
    expect(screen.getByRole('img')).toHaveTextContent('—')
    expect(screen.queryByText('0%')).not.toBeInTheDocument()
  })
  it('shows a failed request as unavailable, rather than a healthy zero chart', () => {
    render(<StudioSummary {...sample} preset='orbit-pro' error />)
    expect(screen.getByRole('status')).toHaveTextContent(
      'Activity could not be loaded'
    )
    expect(screen.queryByText('Chart quota: 1000000')).not.toBeInTheDocument()
  })
})
