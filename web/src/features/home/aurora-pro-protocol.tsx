import { useEffect, useRef, useState } from 'react'

export function AuroraProtocolDemo() {
  const frame = useRef<HTMLIFrameElement>(null)
  const [nearViewport, setNearViewport] = useState(false)
  useEffect(() => {
    if (!frame.current) return
    if (typeof IntersectionObserver === 'undefined') {
      setNearViewport(true)
      return
    }
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) {
          setNearViewport(true)
          observer.disconnect()
        }
      },
      { rootMargin: '320px 0px' }
    )
    observer.observe(frame.current)
    return () => observer.disconnect()
  }, [])
  useEffect(() => {
    const element = frame.current
    if (!element) return
    const syncTheme = () => {
      element.contentWindow?.postMessage(
        {
          kind: 'aurora-demo-theme',
          dark: document.documentElement.classList.contains('dark'),
        },
        '*'
      )
    }
    const resize = (event: MessageEvent) => {
      if (
        event.source === element.contentWindow &&
        event.data?.kind === 'aurora-demo-height' &&
        Number.isFinite(event.data.height)
      ) {
        element.style.height = `${Math.min(3000, Math.max(150, event.data.height))}px`
      }
    }
    const theme = new MutationObserver(syncTheme)
    theme.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['class'],
    })
    window.addEventListener('message', resize)
    element.addEventListener('load', syncTheme)
    syncTheme()
    return () => {
      window.removeEventListener('message', resize)
      element.removeEventListener('load', syncTheme)
      theme.disconnect()
    }
  }, [])
  return (
    <iframe
      ref={frame}
      loading='lazy'
      title='请求路由演示'
      src={
        nearViewport ? '/themes/aurora-white-pro/routing-demo.html' : undefined
      }
      sandbox='allow-scripts'
      style={{ width: '100%', height: 650, border: 0, display: 'block' }}
    />
  )
}
