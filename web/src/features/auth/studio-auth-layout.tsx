import { Link, useLocation } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'
import { useStatus } from '@/hooks/use-status'

import '@/styles/studio-auth.css'

export type StudioAuthPreset =
  | 'aurora-white-pro'
  | 'aurora-studio'
  | 'rose-cloud'
  | 'orbit-pro'

type StudioAuthLayoutProps = {
  children: React.ReactNode
  preset: StudioAuthPreset
  systemName: string
  logo?: string
  loading: boolean
}

function AuroraAccountSwitch() {
  const { t } = useTranslation()
  const { status } = useStatus()
  const path = useLocation({ select: (location) => location.pathname })
  if (
    !['/sign-in', '/sign-up'].includes(path) ||
    !status ||
    status.self_use_mode_enabled ||
    status.register_enabled === false
  ) {
    return null
  }
  const transition = !window.matchMedia?.('(prefers-reduced-motion: reduce)')
    .matches
  return (
    <nav
      className='ap-auth-switch'
      aria-label={t('Account')}
      data-register={path === '/sign-up'}
    >
      <span aria-hidden='true' />
      <Link to='/sign-in' viewTransition={transition}>
        {t('Sign in')}
      </Link>
      <Link to='/sign-up' viewTransition={transition}>
        {t('Create an account')}
      </Link>
    </nav>
  )
}

export function StudioAuthLayout(props: StudioAuthLayoutProps) {
  const { t } = useTranslation()
  const configuredLogo = props.logo?.trim()
  const logo =
    !configuredLogo ||
    configuredLogo ===
      'https://cdn.pixinvent.com/pi-assets/vuexy/admin-template/logo/logo.svg'
      ? '/brand/login-mark.svg'
      : configuredLogo
  const isRose = props.preset === 'rose-cloud'
  const isOrbit = props.preset === 'orbit-pro'
  let title = 'A little clarity. A fresh beginning.'
  let description = 'Leave the noise outside. Your workspace begins here.'
  if (isRose) {
    title = 'Make room for a lovely beginning.'
    description = 'A quiet corner for your next idea. Settle in and carry on.'
  } else if (isOrbit) {
    title = 'Find your rhythm. Explore your orbit.'
    description =
      'One familiar place to return to. A new perspective every day.'
  }

  return (
    <div className={`studio-auth studio-auth--${props.preset}`}>
      <header className='studio-auth-header'>
        <Link
          to='/'
          className='studio-auth-brand'
          aria-label={props.loading ? t('Home') : props.systemName}
        >
          <img src={logo} alt='' width={48} height={48} />
          {props.loading ? (
            <Skeleton className='h-6 w-28' />
          ) : (
            <span>{props.systemName}</span>
          )}
        </Link>
        <Link to='/' className='studio-auth-return'>
          <span aria-hidden='true'>↗</span>
          {t('Back to home')}
        </Link>
      </header>

      <div className='studio-auth-stage'>
        <aside className='studio-auth-editorial' aria-label={t('Welcome')}>
          <div className='studio-auth-editorial-copy'>
            <span className='studio-auth-eyebrow'>
              <i aria-hidden='true' />
              {t('A space of your own')}
            </span>
            <h1>{t(title)}</h1>
            <p>{t(description)}</p>
          </div>

          {!isRose && !isOrbit && (
            <div className='studio-auth-sculpture' aria-hidden='true'>
              <div className='studio-auth-sculpture-shadow' />
              <div className='studio-auth-arch studio-auth-arch-one' />
              <div className='studio-auth-arch studio-auth-arch-two' />
              <div className='studio-auth-arch studio-auth-arch-three' />
              <div className='studio-auth-pearl' />
              <span className='studio-auth-art-label'>
                {t('A fresh perspective')}
              </span>
              <span className='studio-auth-art-spark'>✳</span>
            </div>
          )}
          {isRose && (
            <div className='studio-auth-cloud-art' aria-hidden='true'>
              <div className='studio-auth-cloud-orb' />
              <div className='studio-auth-cloud-petal studio-auth-cloud-petal-one' />
              <div className='studio-auth-cloud-petal studio-auth-cloud-petal-two' />
              <span className='studio-auth-cloud-star'>✦</span>
              <span className='studio-auth-cloud-note'>
                {t('Make yourself at home')}
              </span>
            </div>
          )}
          {isOrbit && (
            <div className='studio-auth-orbit-art' aria-hidden='true'>
              <div className='studio-auth-orbit-grid' />
              <div className='studio-auth-orbit-ring studio-auth-orbit-ring-one' />
              <div className='studio-auth-orbit-ring studio-auth-orbit-ring-two' />
              <div className='studio-auth-orbit-core'>
                <span>✳</span>
              </div>
              <div className='studio-auth-orbit-satellite' />
              <span className='studio-auth-orbit-coordinate'>
                {t('Your next chapter')}
              </span>
            </div>
          )}
          <div className='studio-auth-editorial-footer'>
            <span>{t('A little space. A clear mind.')}</span>
            <span aria-hidden='true'>✳</span>
          </div>
        </aside>

        <main className='studio-auth-form-area'>
          {isRose && (
            <div className='studio-auth-island-note' aria-hidden='true'>
              <span>✿</span>
              {t('Good to see you here')}
            </div>
          )}
          <div className='studio-auth-form-card'>
            <div className='studio-auth-welcome'>
              <div className='studio-auth-form-logo' aria-hidden='true'>
                <img src={logo} alt='' width={56} height={56} />
              </div>
              <span>{t('Welcome to your space')}</span>
            </div>
            {props.preset === 'aurora-white-pro' && <AuroraAccountSwitch />}
            <div className='studio-auth-form-content'>{props.children}</div>
          </div>
          <p className='studio-auth-form-caption'>
            {t('Begin at your own pace.')}
          </p>
        </main>
      </div>
    </div>
  )
}
