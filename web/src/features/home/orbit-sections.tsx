import { ArrowRight, KeyRound, Layers3, Orbit, Sparkles } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { StudioClosing } from './studio-sections-shared'
import { StudioBrand, type StudioPageProps } from './studio-shared'

export default function OrbitSections(props: StudioPageProps) {
  const { t } = useTranslation()
  return (
    <>
      <section className='orbit-path studio-section'>
        <div className='orbit-path-heading'>
          <span className='studio-kicker'>
            {t('Studio home · FROM IDEA TO CONNECTION')}
          </span>
          <h2>{t('Studio home · A clear path forward.')}</h2>
          <p>
            {t(
              'Studio home · Your workflow, with the unnecessary steps removed.'
            )}
          </p>
        </div>
        <div className='orbit-path-steps'>
          <article>
            <span className='orbit-step-number'>01</span>
            <Layers3 aria-hidden='true' />
            <h3>{t('Studio home · Explore the possibilities')}</h3>
            <p>
              {t(
                'Studio home · Review the service catalogue and choose what works for your project.'
              )}
            </p>
            <ArrowRight className='orbit-step-arrow' aria-hidden='true' />
          </article>
          <article>
            <span className='orbit-step-number'>02</span>
            <KeyRound aria-hidden='true' />
            <h3>{t('Studio home · Set up your access')}</h3>
            <p>
              {t(
                'Studio home · Sign in to manage your keys and keep control of how they are used.'
              )}
            </p>
            <ArrowRight className='orbit-step-arrow' aria-hidden='true' />
          </article>
          <article>
            <span className='orbit-step-number'>03</span>
            <Sparkles aria-hidden='true' />
            <h3>{t('Studio home · Make the next move')}</h3>
            <p>
              {t(
                'Studio home · Connect your application, then return to your workspace to review its activity.'
              )}
            </p>
          </article>
        </div>
      </section>
      <section className='orbit-manifesto'>
        <div className='orbit-manifesto-emblem' aria-hidden='true'>
          <Orbit />
        </div>
        <div>
          <StudioBrand systemName={props.systemName} logo={props.logo} />
          <h2>
            {t('Studio home · Less noise.')}
            <br />
            <span>{t('Studio home · More forward.')}</span>
          </h2>
          <p>
            {t(
              'Studio home · The best tools give your ideas room to grow. A considered space, from your first connection to your next chapter.'
            )}
          </p>
        </div>
      </section>
      <StudioClosing {...props} />
    </>
  )
}
