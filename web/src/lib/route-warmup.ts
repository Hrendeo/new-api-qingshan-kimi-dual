import type { RegisteredRouter } from '@tanstack/react-router'

type NetworkInformation = {
  effectiveType?: string
  saveData?: boolean
}

function shouldWarmRoutes(): boolean {
  if (typeof navigator === 'undefined' || navigator.onLine === false) {
    return false
  }

  const connection = (
    navigator as Navigator & { connection?: NetworkInformation }
  ).connection

  return (
    !connection?.saveData &&
    connection?.effectiveType !== 'slow-2g' &&
    connection?.effectiveType !== '2g'
  )
}

/** Warm route code only. Route loaders and authentication guards remain navigation-only. */
export function warmCommonRouteChunks(
  router: RegisteredRouter,
  pathname: string,
  authenticated: boolean
): (() => void) | undefined {
  if (!shouldWarmRoutes()) return
  const isHome = pathname === '/'
  if (!isHome && pathname !== '/sign-in') return
  const routeIds =
    isHome && !authenticated
      ? (['/(auth)/sign-in'] as const)
      : (['/_authenticated', '/_authenticated/dashboard/$section'] as const)
  let cancelled = false

  const warmRoutes = async () => {
    for (const id of routeIds) {
      if (cancelled || document.hidden || !shouldWarmRoutes()) return
      try {
        await router.loadRouteChunk(router.routesById[id])
      } catch {
        // Navigation can retry a speculative download after the network recovers.
        return
      }
    }
  }

  if (typeof window.requestIdleCallback === 'function') {
    const handle = window.requestIdleCallback(() => void warmRoutes())
    return () => {
      cancelled = true
      window.cancelIdleCallback(handle)
    }
  }

  const timer = window.setTimeout(() => void warmRoutes(), 1500)
  return () => {
    cancelled = true
    window.clearTimeout(timer)
  }
}
