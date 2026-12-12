import { Link } from '@tanstack/react-router'
import { ArrowDown, ArrowRight, ArrowUpRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { PublicLayout } from '@/components/layout'
import { Footer } from '@/components/layout/components/footer'
import { useThemeCustomization } from '@/context/theme-customization-provider'
import { useSystemConfig } from '@/hooks/use-system-config'

import '@/styles/brand-pages.css'
import { brandHomeCopy } from './brand-home.locale'

type BrandHomeProps = { isAuthenticated: boolean }
type Preset = 'porcelain-rose' | 'nocturne-jade' | 'atelier-ink'

function RoseArtwork() {
  return (
    <div className='brand-art brand-art-rose' aria-hidden='true'>
      <div className='rose-halo' />
      <div className='rose-disc'>
        <svg viewBox='0 0 360 360' role='presentation'>
          <circle cx='180' cy='180' r='132' />
          <circle cx='180' cy='180' r='106' />
          <path d='M180 83c18 38 49 52 88 54-26 20-34 52-25 94-30-22-63-23-99 0 9-42 1-74-25-94 39-2 70-16 88-54Z' />
          <path d='M180 126c13 28 35 39 64 40-19 15-25 38-18 69-22-16-46-17-73 0 7-31 1-54-18-69 29-1 51-12 64-40Z' />
          <circle cx='180' cy='180' r='9' />
        </svg>
      </div>
      <span className='rose-caption'>EST. FOR EVERYDAY</span>
    </div>
  )
}

function JadeArtwork(props: { label: string }) {
  return (
    <div className='brand-art brand-art-jade' aria-label={props.label}>
      <div className='jade-index'>01 / 03</div>
      <div className='jade-orbit jade-orbit-one' />
      <div className='jade-orbit jade-orbit-two' />
      <div className='jade-core'>一</div>
      <div className='jade-node jade-node-a' />
      <div className='jade-node jade-node-b' />
      <div className='jade-node jade-node-c' />
      <div className='jade-legend'>
        <i /> {props.label}
      </div>
    </div>
  )
}

function AtelierArtwork(props: { label: string }) {
  return (
    <div className='brand-art brand-art-atelier' aria-label={props.label}>
      <div className='atelier-paper'>
        <span>STUDIO / 01</span>
        <b>
          有序
          <br />
          而行
        </b>
        <i />
        <small>ACCOUNT · SERVICE · HISTORY</small>
      </div>
      <div className='atelier-seal'>W</div>
    </div>
  )
}

export default function BrandHome(props: BrandHomeProps) {
  const { i18n } = useTranslation()
  const { systemName, logo } = useSystemConfig()
  const { customization } = useThemeCustomization()
  const preset = customization.preset as Preset
  const isChinese = (i18n.resolvedLanguage || i18n.language)
    .toLowerCase()
    .startsWith('zh')
  const text = isChinese ? brandHomeCopy.zh : brandHomeCopy.en
  const isRose = preset === 'porcelain-rose'
  const isJade = preset === 'nocturne-jade'
  const isAtelier = preset === 'atelier-ink'
  const brandName = systemName || '清山科技'

  return (
    <PublicLayout showMainContainer={false}>
      <main
        className={`brand-home ${isRose ? 'brand-home-rose' : ''} ${isJade ? 'brand-home-jade' : ''} ${isAtelier ? 'brand-home-atelier' : ''}`}
      >
        <section className='brand-hero'>
          <div className='brand-hero-copy'>
            <div className='brand-eyebrow'>
              <span />
              {text.eyebrow}
            </div>
            <h1>
              {isJade && !isChinese
                ? 'A clearer path\nfor every request.'
                : text.title}
            </h1>
            <p className='brand-lede'>{text.body}</p>
            <div className='brand-actions'>
              <Link
                className='brand-action-primary'
                to={props.isAuthenticated ? '/dashboard' : '/sign-in'}
              >
                {props.isAuthenticated ? text.primary : text.signIn}
                <ArrowRight aria-hidden='true' />
              </Link>
              <Link className='brand-action-secondary' to='/pricing'>
                {text.secondary}
                <ArrowUpRight aria-hidden='true' />
              </Link>
            </div>
            {!props.isAuthenticated && (
              <p className='brand-register'>
                {text.note}{' '}
                <Link to='/sign-up'>
                  {text.register}
                  <ArrowUpRight aria-hidden='true' />
                </Link>
              </p>
            )}
          </div>
          <div className='brand-hero-art'>
            {isRose && <RoseArtwork />}
            {isJade && <JadeArtwork label={text.mark} />}
            {isAtelier && <AtelierArtwork label={text.mark} />}
          </div>
          <a className='brand-scroll' href='#brand-overview'>
            <ArrowDown aria-hidden='true' /> <span>{text.note}</span>
          </a>
          <div className='brand-side-index' aria-hidden='true'>
            01 — 03
          </div>
        </section>
        <section id='brand-overview' className='brand-overview'>
          <div className='brand-overview-heading'>
            <span>
              {brandName} / {text.mark}
            </span>
            <h2>{text.section}</h2>
            <p>{text.sectionBody}</p>
          </div>
          <div className='brand-principles'>
            {[text.itemA, text.itemB, text.itemC].map((item, index) => (
              <div className='brand-principle' key={item}>
                <span>0{index + 1}</span>
                <strong>{item}</strong>
                <i aria-hidden='true' />
              </div>
            ))}
          </div>
        </section>
        <section className='brand-closing'>
          {logo && <img src={logo} alt='' loading='lazy' />}
          <span>{text.footer}</span>
          <Link to={props.isAuthenticated ? '/dashboard' : '/sign-in'}>
            {props.isAuthenticated ? text.primary : text.signIn}
            <ArrowRight aria-hidden='true' />
          </Link>
        </section>
      </main>
      <Footer />
    </PublicLayout>
  )
}
