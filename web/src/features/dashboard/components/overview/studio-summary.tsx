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
import { Link } from '@tanstack/react-router'
import {
  ArrowUpRight,
  ChartNoAxesCombined,
  Wallet,
  type LucideIcon,
} from 'lucide-react'
import { lazy, Suspense } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { formatNumber } from '@/lib/format'

import type { QuotaDataItem } from '../../types'
import { StatCard } from '../ui/stat-card'

export type StudioPreset =
  | 'aurora-studio'
  | 'aurora-white-pro'
  | 'rose-cloud'
  | 'orbit-pro'

const ActivityChart = lazy(() =>
  import('../models/model-charts').then((module) => ({
    default: module.ModelCharts,
  }))
)

interface StudioSummaryProps {
  preset: StudioPreset
  items: {
    key: string
    title: string
    value: string
    desc: string
    icon: LucideIcon
    tone: 'accent-1' | 'accent-2' | 'accent-3'
    sparkline?: number[]
  }[]
  balance: string
  remainingShare: number | null
  recentUsage: string
  runway: string
  health: string
  data: QuotaDataItem[]
  loading: boolean
  error: boolean
}

export function StudioSummary(props: StudioSummaryProps) {
  const { t } = useTranslation()
  const share =
    props.remainingShare === null
      ? null
      : Math.min(1, Math.max(0, props.remainingShare))
  const metrics = (
    <div className='studio-metric-grid'>
      {props.items.map((item, index) => (
        <article
          className={`studio-metric studio-metric-${index + 1}`}
          key={item.key}
        >
          <StatCard
            title={item.title}
            value={item.value}
            description={item.desc}
            icon={item.icon}
            tone={item.tone}
            sparkline={props.error ? undefined : item.sparkline}
            sparklineVariant={props.preset === 'rose-cloud' ? 'bars' : 'line'}
            loading={props.loading}
            error={props.error && item.key === 'todayUsage'}
          />
        </article>
      ))}
    </div>
  )
  const balance = (
    <section
      className='studio-balance studio-surface'
      aria-label={t('Credit remaining')}
    >
      <div className='studio-panel-heading'>
        <span className='studio-icon-tile'>
          <Wallet aria-hidden='true' />
        </span>
        <h3>{t('Credit remaining')}</h3>
        <span className='studio-soft-badge'>{props.health}</span>
      </div>
      <div className='studio-balance-center'>
        <div>
          <p className='studio-big-number'>{props.balance}</p>
          <p className='studio-muted'>{t('Available balance')}</p>
        </div>
        <div
          className='studio-credit-ring'
          role='img'
          aria-label={t(
            'Remaining share of current balance plus cumulative usage'
          )}
        >
          <svg viewBox='0 0 120 120' aria-hidden='true'>
            <circle cx='60' cy='60' r='49' className='studio-ring-track' />
            <circle
              cx='60'
              cy='60'
              r='49'
              className='studio-ring-value'
              pathLength='100'
              strokeDasharray={`${(share ?? 0) * 100} 100`}
            />
          </svg>
          <strong>
            {share === null ? '—' : `${formatNumber(Math.round(share * 100))}%`}
          </strong>
        </div>
      </div>
      <p className='studio-ring-caption'>
        {t('Remaining share of current balance plus cumulative usage')}
      </p>
      <dl className='studio-balance-details'>
        <div>
          <dt>{t('Last 24h usage')}</dt>
          <dd>{props.error ? '—' : props.recentUsage}</dd>
        </div>
        <div>
          <dt>{t('Runway')}</dt>
          <dd>{props.error ? '—' : props.runway}</dd>
        </div>
      </dl>
      <Button className='studio-wallet-button' render={<Link to='/wallet' />}>
        {t('Manage balance')}
        <ArrowUpRight aria-hidden='true' />
      </Button>
    </section>
  )
  const chart = (
    <section
      className='studio-activity studio-surface'
      aria-label={t('Activity over the last 24 hours')}
    >
      <div className='studio-panel-heading'>
        <span className='studio-icon-tile'>
          <ChartNoAxesCombined aria-hidden='true' />
        </span>
        <div>
          <h3>{t('Activity over the last 24 hours')}</h3>
          <p className='studio-muted'>{t('Your actual usage, by model.')}</p>
        </div>
      </div>
      {props.error ? (
        <p className='studio-chart-message' role='status'>
          {t('Activity could not be loaded. Please try again later.')}
        </p>
      ) : (
        <Suspense fallback={<Skeleton className='m-5 h-64' />}>
          <ActivityChart
            data={props.data}
            loading={props.loading}
            timeGranularity='hour'
            defaultChartTab={
              props.preset === 'orbit-pro' ? 'proportion' : 'trend'
            }
          />
        </Suspense>
      )}
    </section>
  )
  if (props.preset === 'aurora-studio' || props.preset === 'aurora-white-pro') {
    return (
      <div className='studio-summary-aurora'>
        {metrics}
        <div className='studio-aurora-analysis'>
          {chart}
          {balance}
        </div>
      </div>
    )
  }
  if (props.preset === 'rose-cloud') {
    return (
      <div className='studio-summary-rose'>
        <div className='studio-rose-top'>
          {balance}
          {metrics}
        </div>
        {chart}
      </div>
    )
  }
  return (
    <div className='studio-summary-orbit'>
      {balance}
      <div className='studio-orbit-analysis'>
        {metrics}
        {chart}
      </div>
    </div>
  )
}
