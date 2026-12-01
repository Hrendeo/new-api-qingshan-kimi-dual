import { Link } from '@tanstack/react-router'
import {
  ArrowUpRight,
  Aperture,
  KeyRound,
  Layers3,
  MoveUpRight,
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

const loadRoseCloudSections = () => import('./rose-cloud-sections')

export function RoseCloudHome(props: StudioPageProps) {
  const { t } = useTranslation()
  return (
    <>
      <section className='rosecloud-hero'>
        <div className='rosecloud-copy'>
          <StudioBrand systemName={props.systemName} logo={props.logo} />
          <Badge variant='outline' className='studio-eyebrow'>
            {t('Studio home · A softer side of getting things done')}
          </Badge>
          <h1>
            {t('Studio home · Big ideas.')}
            <br />
            {t('Studio home · A lighter')}
            <br />
            <em>{t('Studio home · everyday.')}</em>
            <span className='rosecloud-heading-flower' aria-hidden='true'>
              <Aperture />
            </span>
          </h1>
          <p>
            {t(
              'Studio home · A warm welcome to your next chapter. Discover services, organise your access, and find a rhythm that feels like yours.'
            )}
          </p>
          <StudioActions
            isAuthenticated={props.isAuthenticated}
            canRegister={props.canRegister}
          />
        </div>
        <div className='rosecloud-collage'>
          <div className='rosecloud-sun' aria-hidden='true'>
            <div />
            <div />
            <div />
            <div />
            <span>
              <Aperture />
            </span>
          </div>
          <div className='rosecloud-note'>
            <span>{t('Studio home · A NOTE TO YOUR FUTURE SELF')}</span>
            <p>
              {t('Studio home · Make something')}
              <br />
              <strong>{t('Studio home · wonderful.')}</strong>
            </p>
            <Sparkles aria-hidden='true' />
          </div>
          <div className='rosecloud-directory'>
            <div className='rosecloud-directory-header'>
              <span>{t('Studio home · A few good places to start')}</span>
              <MoveUpRight aria-hidden='true' />
            </div>
            <Button variant='ghost' render={<Link to='/pricing' />}>
              <Layers3 aria-hidden='true' />
              <span>{t('Studio home · The service collection')}</span>
              <ArrowUpRight aria-hidden='true' />
            </Button>
            <Button
              role='link'
              variant='ghost'
              render={
                <Link to={props.isAuthenticated ? '/keys' : '/sign-in'} />
              }
            >
              <KeyRound aria-hidden='true' />
              <span>{t('Studio home · Your access essentials')}</span>
              <ArrowUpRight aria-hidden='true' />
            </Button>
          </div>
          <Badge className='rosecloud-sticker' variant='secondary'>
            <span aria-hidden='true'>↗</span>
            {t('Studio home · Made for your everyday')}
          </Badge>
        </div>
      </section>
      <DeferredHomeSection load={loadRoseCloudSections} pageProps={props} />
    </>
  )
}
