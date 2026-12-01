import { CircleDot, Code2, KeyRound, Layers3, Orbit } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'

import { DeferredHomeSection } from './deferred-home-section'
import { StudioActions, type StudioPageProps } from './studio-shared'

const loadOrbitSections = () => import('./orbit-sections')

export function OrbitHome(props: StudioPageProps) {
  const { t } = useTranslation()
  return (
    <>
      <section className='orbit-hero'>
        <div className='orbit-hero-copy'>
          <Badge variant='outline' className='studio-eyebrow'>
            <CircleDot aria-hidden='true' />
            {t('Studio home · YOUR IDEAS, IN MOTION')}
          </Badge>
          <h1>
            {t('Studio home · One workspace.')}
            <br />
            <span>{t('Studio home · A wider orbit.')}</span>
          </h1>
          <p>
            {t(
              'Studio home · Connect your next idea to the services behind it. A focused control centre for access, activity and everything in between.'
            )}
          </p>
          <StudioActions
            isAuthenticated={props.isAuthenticated}
            canRegister={props.canRegister}
          />
          <div className='orbit-hero-caption'>
            <span />
            {t('Studio home · Designed around the way you work')}
          </div>
        </div>
        <div
          className='orbit-map'
          role='img'
          aria-label={t(
            'Studio home · Illustration connecting your workspace, access keys and services'
          )}
        >
          <div className='orbit-map-ring orbit-map-ring-one' />
          <div className='orbit-map-ring orbit-map-ring-two' />
          <div className='orbit-map-ring orbit-map-ring-three' />
          <div className='orbit-map-core'>
            <div className='orbit-map-mark'>
              {props.logo ? (
                <img src={props.logo} alt='' width='48' height='48' />
              ) : (
                <Orbit aria-hidden='true' />
              )}
            </div>
            <span>{props.systemName}</span>
          </div>
          <div className='orbit-map-node orbit-map-node-one'>
            <KeyRound aria-hidden='true' />
            <span>{t('Studio home · Access')}</span>
          </div>
          <div className='orbit-map-node orbit-map-node-two'>
            <Layers3 aria-hidden='true' />
            <span>{t('Studio home · Services')}</span>
          </div>
          <div className='orbit-map-node orbit-map-node-three'>
            <Code2 aria-hidden='true' />
            <span>{t('Studio home · Your ideas')}</span>
          </div>
          <span
            className='orbit-map-star orbit-map-star-one'
            aria-hidden='true'
          >
            ✦
          </span>
          <span
            className='orbit-map-star orbit-map-star-two'
            aria-hidden='true'
          >
            ✦
          </span>
          <small>{t('Studio home · A view of how it fits together')}</small>
        </div>
      </section>
      <DeferredHomeSection load={loadOrbitSections} pageProps={props} />
    </>
  )
}
