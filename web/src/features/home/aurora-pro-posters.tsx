import { ChevronLeft, ChevronRight } from 'lucide-react'
import { type CSSProperties, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

export function AuroraPosters(props: { models: string[] }) {
  const { t } = useTranslation()
  const [active, setActive] = useState(0)
  const [visible, setVisible] = useState(false)
  const [nearby, setNearby] = useState(false)
  const [posters, setPosters] = useState<('loaded' | 'failed')[]>([])
  const [paused, setPaused] = useState(false)
  const container = useRef<HTMLDivElement>(null)
  const start = useRef(0)
  const total = props.models.length
  const ready = total > 0 && posters.length === total
  const shift = (direction: number) => {
    if (ready) setActive((i) => (i + direction + total) % total)
  }
  useEffect(() => {
    if (!container.current) return
    if (typeof IntersectionObserver === 'undefined') {
      setNearby(true)
      setVisible(true)
      return
    }
    const warm = new IntersectionObserver(
      ([entry]) => {
        if (!entry.isIntersecting) return
        setNearby(true)
        warm.disconnect()
      },
      { rootMargin: '240px 0px' }
    )
    const watch = new IntersectionObserver(([entry]) =>
      setVisible(entry.isIntersecting)
    )
    warm.observe(container.current)
    watch.observe(container.current)
    return () => {
      warm.disconnect()
      watch.disconnect()
    }
  }, [])
  useEffect(() => {
    if (!nearby || !total) return
    let cancelled = false
    const warm = async () => {
      const results: ('loaded' | 'failed')[] = []
      for (let i = 0; !cancelled && i < total; i += 2) {
        const batch = props.models.slice(i, i + 2).map((_, offset) => {
          return new Promise<'loaded' | 'failed'>((resolve) => {
            const image = new Image()
            image.decoding = 'async'
            image.fetchPriority = 'low'
            image.addEventListener(
              'load',
              async () => {
                try {
                  if (image.decode) await image.decode()
                  resolve('loaded')
                } catch {
                  resolve('failed')
                }
              },
              { once: true }
            )
            image.addEventListener('error', () => resolve('failed'), {
              once: true,
            })
            image.src = `/themes/aurora-white-pro/poster-${i + offset + 1}.webp?v=q60`
          })
        })
        results.push(...(await Promise.all(batch)))
      }
      if (!cancelled) setPosters(results)
    }
    void warm()
    return () => {
      cancelled = true
    }
  }, [nearby, props.models, total])
  useEffect(() => {
    if (
      !visible ||
      !ready ||
      total < 2 ||
      paused ||
      matchMedia('(prefers-reduced-motion: reduce)').matches
    ) {
      return
    }
    const timer = window.setInterval(() => {
      if (!document.hidden) setActive((i) => (i + 1) % total)
    }, 1800)
    return () => window.clearInterval(timer)
  }, [visible, paused, ready, total])
  return (
    <div
      ref={container}
      role='region'
      aria-label={t('Model poster carousel')}
      aria-busy={!ready}
      className={`ap-posters${ready ? ' ap-posters-ready' : ''}`}
      onPointerEnter={() => setPaused(true)}
      onPointerLeave={() => setPaused(false)}
      onFocus={() => setPaused(true)}
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) setPaused(false)
      }}
      tabIndex={ready ? 0 : -1}
      onKeyDown={(event) => {
        if (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft') return
        event.preventDefault()
        shift(event.key === 'ArrowRight' ? 1 : -1)
      }}
      onPointerDown={(event) => {
        if (
          event.button !== 0 ||
          (event.target as HTMLElement).closest('button')
        ) {
          return
        }
        start.current = event.clientX
        event.currentTarget.setPointerCapture(event.pointerId)
      }}
      onPointerUp={(event) => {
        if (!event.currentTarget.hasPointerCapture(event.pointerId)) return
        const distance = event.clientX - start.current
        event.currentTarget.releasePointerCapture(event.pointerId)
        if (Math.abs(distance) > 36) shift(distance < 0 ? 1 : -1)
      }}
    >
      {ready &&
        props.models.map((model, i) => {
          const delta = (i - active + total) % total
          const offset = delta > total / 2 ? delta - total : delta
          if (Math.abs(offset) > 2 || posters[i] !== 'loaded') {
            return null
          }
          return (
            <img
              key={model}
              style={
                {
                  '--offset': offset,
                  '--distance': Math.abs(offset),
                  zIndex: 3 - Math.abs(offset),
                } as CSSProperties
              }
              aria-hidden={offset !== 0}
              src={`/themes/aurora-white-pro/poster-${i + 1}.webp?v=q60`}
              alt={model}
              draggable={false}
              decoding='async'
              loading='eager'
            />
          )
        })}
      {ready && posters[active] === 'failed' && (
        <div
          className='ap-poster-fallback'
          role='img'
          aria-label={props.models[active]}
        >
          {props.models[active]}
        </div>
      )}
      <Button
        hidden={!ready || total < 2}
        size='icon'
        variant='outline'
        className='ap-prev'
        aria-label={t('Previous')}
        onClick={() => shift(-1)}
      >
        <ChevronLeft />
      </Button>
      <Button
        hidden={!ready || total < 2}
        size='icon'
        variant='outline'
        className='ap-next'
        aria-label={t('Next')}
        onClick={() => shift(1)}
      >
        <ChevronRight />
      </Button>
    </div>
  )
}
