import { useCallback, useEffect, useState } from 'react'
import { create } from 'zustand'

import { ROLE } from '@/lib/roles'
import { DEFAULT_SITE_THEME } from '@/lib/theme-customization'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

// Registered only by the site theme editor. Providers live above the router.
const usePreviewScope = create<{ active: boolean }>(() => ({ active: false }))

export function useSiteThemePreviewScope() {
  useEffect(() => {
    usePreviewScope.setState({ active: true })
    return () => {
      usePreviewScope.setState({ active: false })
    }
  }, [])
}

export function useCanPreviewSiteTheme() {
  const active = usePreviewScope((state) => state.active)
  const isAdmin = useAuthStore(
    (state) => (state.auth.user?.role ?? 0) >= ROLE.ADMIN
  )
  return active && isAdmin
}

/** A preview lasts only until refresh or the next published site identity. */
export function useSiteThemePreview<T extends string>() {
  const allowed = useCanPreviewSiteTheme()
  const site = useSystemConfigStore(
    (state) => state.config.siteTheme ?? DEFAULT_SITE_THEME
  )
  const version = JSON.stringify([
    site.revision,
    site.preset,
    site.font,
    site.mode,
    site.language,
  ])
  const [preview, setPreview] = useState<{ value: T; version: string } | null>(
    null
  )
  if (preview && (!allowed || preview.version !== version)) setPreview(null)

  const setValue = useCallback(
    (value: T) => {
      if (allowed) setPreview({ value, version })
    },
    [allowed, version]
  )
  const reset = useCallback(() => setPreview(null), [])
  return [
    allowed && preview?.version === version ? preview.value : undefined,
    setValue,
    reset,
  ] as const
}
