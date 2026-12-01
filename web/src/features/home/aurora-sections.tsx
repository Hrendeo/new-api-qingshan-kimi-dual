import { useTranslation } from 'react-i18next'

import { ServiceCollection, StudioClosing } from './studio-sections-shared'
import type { StudioPageProps } from './studio-shared'

export default function AuroraSections(props: StudioPageProps) {
  const { t } = useTranslation()
  return (
    <>
      <section className='studio-section aurora-foundation'>
        <div className='studio-section-heading'>
          <span className='studio-kicker'>
            {t('Studio home · THE EVERYDAY, ELEVATED')}
          </span>
          <h2>
            {t('Studio home · Everything essential.')}
            <br />
            {t('Studio home · Nothing in your way.')}
          </h2>
          <p>
            {t('Studio home · Considered tools for the work you do every day.')}
          </p>
        </div>
        <ServiceCollection />
      </section>
      <StudioClosing {...props} />
    </>
  )
}
