import { Link } from '@tanstack/react-router'
import {
  ArrowUpRight,
  Blocks,
  Command,
  KeyRound,
  LayoutGrid,
  Sparkles,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

import { DeferredHomeSection } from './deferred-home-section'
import {
  StudioActions,
  StudioBrand,
  type StudioPageProps,
} from './studio-shared'

const loadAuroraSections = () => import('./aurora-sections')

export function AuroraHome(props: StudioPageProps) {
  const { t } = useTranslation()
  return (
    <>
      <section className='aurora-hero'>
        <div className='aurora-glow aurora-glow-left' aria-hidden='true' />
        <div className='aurora-glow aurora-glow-right' aria-hidden='true' />
        <div className='aurora-intro'>
          <Badge variant='outline' className='studio-eyebrow'>
            <Sparkles aria-hidden='true' />
            {t('Studio home · A little more clarity. A lot more possibility.')}
          </Badge>
          <h1>
            {t('Studio home · Space to think.')}
            <br />
            <span>{t('Studio home · Freedom to build.')}</span>
          </h1>
          <p>
            {t(
              'Studio home · Bring your services, access and everyday work into one beautifully clear workspace. Less to navigate. More to create.'
            )}
          </p>
          <StudioActions
            isAuthenticated={props.isAuthenticated}
            canRegister={props.canRegister}
          />
        </div>
        <div className='aurora-workspace'>
          <div className='aurora-window-heading'>
            <StudioBrand systemName={props.systemName} logo={props.logo} />
            <Badge variant='secondary'>
              {t('Studio home · Your starting point')}
            </Badge>
          </div>
          <div className='aurora-window-body'>
            <aside className='aurora-window-rail' aria-hidden='true'>
              <LayoutGrid />
              <Blocks />
              <KeyRound />
              <Command />
            </aside>
            <div className='aurora-window-main'>
              <div className='aurora-window-greeting'>
                <span>{t('Studio home · A fresh perspective')}</span>
                <h2>{t('Studio home · What will you create today?')}</h2>
                <p>
                  {t(
                    'Studio home · Start with the essentials. Make the rest your own.'
                  )}
                </p>
              </div>
              <div className='aurora-shortcuts'>
                <Button
                  role='link'
                  variant='outline'
                  className='aurora-shortcut'
                  render={<Link to='/pricing' />}
                >
                  <span className='studio-icon'>
                    <Blocks aria-hidden='true' />
                  </span>
                  <span>
                    {t('Studio home · Discover services')}
                    <small>
                      {t('Studio home · Find the right fit for your next idea')}
                    </small>
                  </span>
                  <ArrowUpRight aria-hidden='true' />
                </Button>
                <Button
                  role='link'
                  variant='outline'
                  className='aurora-shortcut'
                  render={
                    <Link
                      to={props.isAuthenticated ? '/dashboard' : '/sign-in'}
                    />
                  }
                >
                  <span className='studio-icon'>
                    <LayoutGrid aria-hidden='true' />
                  </span>
                  <span>
                    {t('Studio home · Open your workspace')}
                    <small>
                      {t('Studio home · Everything you need, in one place')}
                    </small>
                  </span>
                  <ArrowUpRight aria-hidden='true' />
                </Button>
              </div>
            </div>
          </div>
        </div>
      </section>
      <DeferredHomeSection load={loadAuroraSections} pageProps={props} />
    </>
  )
}
