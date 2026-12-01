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
  KeyRound,
  Layers3,
  ReceiptText,
  Sparkles,
  Wallet,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { useDashboardContentVisibility } from '../../hooks/use-status-data'
import { AnnouncementsPanel } from './announcements-panel'
import { ApiInfoPanel } from './api-info-panel'
import { FAQPanel } from './faq-panel'
import { PerformanceHealthPanel } from './performance-health-panel'
import type { StudioPreset } from './studio-summary'
import { SummaryCards } from './summary-cards'
import { UptimePanel } from './uptime-panel'

function WorkspaceActions(props: { admin: boolean; vertical?: boolean }) {
  const { t } = useTranslation()
  return (
    <nav
      className={
        props.vertical
          ? 'studio-shortcuts studio-shortcuts-vertical'
          : 'studio-shortcuts'
      }
      aria-label={t('Workspace shortcuts')}
    >
      <Button variant='outline' render={<Link to='/keys' />}>
        <KeyRound aria-hidden='true' />
        {t('API Keys')}
        <ArrowUpRight aria-hidden='true' />
      </Button>
      <Button variant='outline' render={<Link to='/usage-logs' />}>
        <ReceiptText aria-hidden='true' />
        {t('Usage Logs')}
        <ArrowUpRight aria-hidden='true' />
      </Button>
      <Button variant='outline' render={<Link to='/wallet' />}>
        <Wallet aria-hidden='true' />
        {t('Wallet')}
        <ArrowUpRight aria-hidden='true' />
      </Button>
      {props.admin && (
        <Button variant='outline' render={<Link to='/channels' />}>
          <Layers3 aria-hidden='true' />
          {t('Channels')}
          <ArrowUpRight aria-hidden='true' />
        </Button>
      )}
    </nav>
  )
}

export function StudioOverview(props: { preset: StudioPreset }) {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const name = useSystemConfigStore((state) => state.config.systemName)
  const visibility = useDashboardContentVisibility()
  const isAdmin = Boolean(user?.role && user.role >= ROLE.ADMIN)
  const greeting = (
    <div className='studio-greeting'>
      <span className='studio-eyebrow'>
        <Sparkles aria-hidden='true' />
        {name}
      </span>
      <h2>{t('Your workspace, in focus.')}</h2>
      <p>{t('Balance, activity and the tools you need. All in one place.')}</p>
    </div>
  )
  const panels = (
    <div className='studio-information'>
      {isAdmin && (
        <div className='studio-health'>
          <PerformanceHealthPanel />
        </div>
      )}
      {visibility.apiInfo && <ApiInfoPanel />}
      {visibility.announcements && <AnnouncementsPanel />}
      {visibility.faq && <FAQPanel />}
      {visibility.uptimeKuma && <UptimePanel />}
    </div>
  )
  let content
  if (props.preset === 'aurora-studio' || props.preset === 'aurora-white-pro') {
    content = (
      <>
        <header className='studio-welcome studio-welcome-aurora'>
          {greeting}
          <WorkspaceActions admin={isAdmin} />
        </header>
        <SummaryCards studioPreset={props.preset} />
        {panels}
      </>
    )
  } else if (props.preset === 'rose-cloud') {
    content = (
      <div className='studio-rose-workspace'>
        <aside className='studio-rose-rail'>
          <header className='studio-welcome studio-welcome-rose'>
            {greeting}
            <span className='studio-orbit-decoration' aria-hidden='true' />
          </header>
          <WorkspaceActions admin={isAdmin} vertical />
        </aside>
        <div className='studio-workspace-main'>
          <SummaryCards studioPreset={props.preset} />
          {panels}
        </div>
      </div>
    )
  } else {
    content = (
      <>
        <header className='studio-welcome studio-welcome-orbit'>
          {greeting}
          <Button render={<Link to='/playground' />}>
            {t('Open Playground')}
            <ArrowUpRight aria-hidden='true' />
          </Button>
          <span className='studio-orbit-decoration' aria-hidden='true' />
        </header>
        <WorkspaceActions admin={isAdmin} />
        <SummaryCards studioPreset={props.preset} />
        {panels}
      </>
    )
  }
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Overview')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className={`studio-console studio-${props.preset}`}>{content}</div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
