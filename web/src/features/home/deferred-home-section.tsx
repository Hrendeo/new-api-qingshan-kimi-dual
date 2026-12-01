import { useEffect, useRef, useState, type ComponentType } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

import type { StudioPageProps } from './studio-shared'

type SectionModule = { default: ComponentType<StudioPageProps> }

type DeferredHomeSectionProps = {
  load: () => Promise<SectionModule>
  pageProps: StudioPageProps
}

/** Keep secondary content and its dependencies off the first-paint path. */
export function DeferredHomeSection({
  load,
  pageProps,
}: DeferredHomeSectionProps) {
  const { t } = useTranslation()
  const boundary = useRef<HTMLDivElement>(null)
  const [Content, setContent] = useState<ComponentType<StudioPageProps> | null>(
    null
  )
  const [failed, setFailed] = useState(false)
  const [requested, setRequested] = useState(false)
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const node = boundary.current
    if (!node) return
    if (typeof IntersectionObserver === 'undefined') {
      setRequested(true)
      return
    }
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          setRequested(true)
          observer.disconnect()
        }
      },
      { rootMargin: '240px 0px' }
    )
    observer.observe(node)
    return () => observer.disconnect()
  }, [])

  useEffect(() => {
    if (!requested || Content) return
    let active = true
    load()
      .then((module) => {
        if (active) setContent(() => module.default)
      })
      .catch(() => {
        if (active) setFailed(true)
      })
    return () => {
      active = false
    }
  }, [requested, load, Content, attempt])

  return (
    <div
      ref={boundary}
      className={Content ? 'studio-deferred is-ready' : 'studio-deferred'}
    >
      {Content ? (
        <Content {...pageProps} />
      ) : (
        <div className='studio-deferred-placeholder'>
          <span aria-hidden='true' className='studio-deferred-line' />
          <Button
            variant='outline'
            onClick={() => {
              setFailed(false)
              setRequested(true)
              setAttempt((value) => value + 1)
            }}
          >
            {failed ? t('Retry') : t('Learn more')}
          </Button>
        </div>
      )}
    </div>
  )
}
