import { Flower2, KeyRound, Layers3 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { StudioClosing } from './studio-sections-shared'
import type { StudioPageProps } from './studio-shared'

export default function RoseCloudSections(props: StudioPageProps) {
  const { t } = useTranslation()
  return (
    <>
      <section className='rosecloud-editorial studio-section'>
        <div className='rosecloud-section-intro'>
          <span className='studio-kicker'>
            {t('Studio home · SMALL DETAILS. BETTER DAYS.')}
          </span>
          <h2>
            {t('Studio home · A good place')}
            <br />
            {t('Studio home · to begin again.')}
          </h2>
          <p>
            {t(
              'Studio home · Give the practical things a proper home, and leave more space for your ideas.'
            )}
          </p>
        </div>
        <div className='rosecloud-stories'>
          <article>
            <span className='rosecloud-story-index'>01</span>
            <div>
              <h3>{t('Studio home · Find your next connection')}</h3>
              <p>
                {t(
                  'Studio home · Explore the available services at your own pace. Clear information helps you choose what fits.'
                )}
              </p>
            </div>
            <Layers3 aria-hidden='true' />
          </article>
          <article>
            <span className='rosecloud-story-index'>02</span>
            <div>
              <h3>{t('Studio home · Keep the essentials close')}</h3>
              <p>
                {t(
                  'Studio home · Keys, account details and usage records belong together. Your workspace keeps them within reach.'
                )}
              </p>
            </div>
            <KeyRound aria-hidden='true' />
          </article>
          <article>
            <span className='rosecloud-story-index'>03</span>
            <div>
              <h3>{t('Studio home · Return with a fresh perspective')}</h3>
              <p>
                {t(
                  'Studio home · A familiar place to pick up where you left off, whenever your next idea arrives.'
                )}
              </p>
            </div>
            <Flower2 aria-hidden='true' />
          </article>
        </div>
      </section>
      <StudioClosing {...props} />
    </>
  )
}
