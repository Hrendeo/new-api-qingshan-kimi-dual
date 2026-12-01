import { useEffect, useRef } from 'react'

const count = 18
const points = Array.from({ length: count }, (_, i) => {
  const y = (2 * i + 1) / count - 1
  const radius = Math.sqrt(1 - y * y)
  const angle = i * Math.PI * (3 - Math.sqrt(5))
  return [
    180 * Math.cos(angle) * radius,
    180 * y,
    180 * Math.sin(angle) * radius,
  ]
})

export function AuroraGlobe() {
  const canvas = useRef<HTMLCanvasElement>(null)
  useEffect(() => {
    const element = canvas.current
    const ctx = element?.getContext('2d')
    if (!element || !ctx) return
    const still = matchMedia('(prefers-reduced-motion: reduce)')
    const logos = new Image()
    let visible = false
    let frame = 0
    let previous = 0
    let angle = 0
    let tilt = 0
    let pointerX = 0,
      pointerY = 0
    let dragging = false
    let focus:
      | {
          fromX: number
          fromY: number
          endX: number
          endY: number
          start: number
          duration: number
        }
      | undefined
    const render = (now: number) => {
      frame = 0
      if (!visible || document.hidden || still.matches || !logos.naturalWidth) {
        return
      }
      if (now - previous >= 33) {
        const elapsed = previous ? Math.min(3, (now - previous) / 16.667) : 1
        if (focus) {
          const progress = Math.min(1, (now - focus.start) / focus.duration)
          const ease = 1 - (1 - progress) ** 3
          tilt = focus.fromX + (focus.endX - focus.fromX) * ease
          angle = focus.fromY + (focus.endY - focus.fromY) * ease
          if (progress >= 1) focus = undefined
        } else if (!dragging) {
          const dx = pointerX - 350,
            dy = pointerY - 300
          const speed =
            0.003 + (Math.hypot(dx, dy) / Math.hypot(350, 300)) * 0.01
          tilt += (dy / 600) * speed * elapsed
          angle += (dx / 700) * speed * elapsed
        }
        previous = now
        ctx.clearRect(0, 0, 700, 600)
        const cos = Math.cos(angle),
          sin = Math.sin(angle)
        points.forEach(([x, y, z], i) => {
          const depth = x * sin + z * cos
          const size = (48 * (depth + 200)) / 300
          ctx.globalAlpha = Math.max(0.2, Math.min(1, (depth + 150) / 200))
          ctx.drawImage(
            logos,
            (i % 9) * 64,
            0,
            64,
            64,
            350 + x * cos - z * sin - size / 2,
            300 + y * Math.cos(tilt) + depth * Math.sin(tilt) - size / 2,
            size,
            size
          )
        })
        element.style.opacity = '1'
        if (element.parentElement) {
          element.parentElement.dataset.animated = 'true'
        }
      }
      frame = requestAnimationFrame(render)
    }
    const sync = () => {
      cancelAnimationFrame(frame)
      if (still.matches) {
        element.style.opacity = '0'
        if (element.parentElement) {
          element.parentElement.dataset.animated = 'false'
        }
      }
      if (visible && !document.hidden && !still.matches) {
        frame = requestAnimationFrame(render)
      }
    }
    const locate = (event: PointerEvent) => {
      const box = element.getBoundingClientRect()
      pointerX = ((event.clientX - box.left) * 700) / box.width
      pointerY = ((event.clientY - box.top) * 600) / box.height
    }
    const down = (event: PointerEvent) => {
      locate(event)
      for (const [x, y, z] of points) {
        const depth = x * Math.sin(angle) + z * Math.cos(angle)
        const px = 350 + x * Math.cos(angle) - z * Math.sin(angle)
        const py = 300 + y * Math.cos(tilt) + depth * Math.sin(tilt)
        if (
          Math.hypot(pointerX - px, pointerY - py) <
          (20 * (depth + 200)) / 300
        ) {
          const endX = -Math.atan2(y, Math.hypot(x, z)),
            endY = Math.atan2(x, z)
          focus = {
            fromX: tilt,
            fromY: angle,
            endX,
            endY,
            start: performance.now(),
            duration: Math.min(
              2000,
              Math.max(800, Math.hypot(endX - tilt, endY - angle) * 1000)
            ),
          }
        }
      }
      dragging = true
      element.setPointerCapture(event.pointerId)
    }
    const move = (event: PointerEvent) => {
      locate(event)
      if (!dragging) return
      angle += event.movementX * 0.002
      tilt += event.movementY * 0.002
    }
    const up = () => {
      dragging = false
    }
    const observer = new IntersectionObserver(([entry]) => {
      visible = entry.isIntersecting
      sync()
    })
    observer.observe(element)
    element.addEventListener('pointermove', move)
    element.addEventListener('pointerdown', down)
    element.addEventListener('lostpointercapture', up)
    document.addEventListener('visibilitychange', sync)
    still.addEventListener('change', sync)
    logos.addEventListener('load', sync)
    logos.src = '/themes/aurora-white-pro/logos.webp'
    return () => {
      cancelAnimationFrame(frame)
      observer.disconnect()
      element.removeEventListener('pointermove', move)
      element.removeEventListener('pointerdown', down)
      element.removeEventListener('lostpointercapture', up)
      document.removeEventListener('visibilitychange', sync)
      still.removeEventListener('change', sync)
      logos.removeEventListener('load', sync)
    }
  }, [])
  return (
    <div className="ap-globe" aria-hidden="true">
      <canvas ref={canvas} width={700} height={600} />
    </div>
  )
}
