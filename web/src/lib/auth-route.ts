import { redirect } from '@tanstack/react-router'

import { resolveAuthentication } from '@/lib/auth-session'
import { getServerErrorStatus } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

export class SessionCheckUnavailableError extends Error {
  readonly status: number | undefined

  constructor(cause: unknown) {
    super('Unable to verify your session. Please retry shortly.')
    this.name = 'SessionCheckUnavailableError'
    this.status = getServerErrorStatus(cause)
  }
}

export async function requireRouteAuthentication(
  locationHref: string
): Promise<void> {
  const outcome = await resolveAuthentication()
  if (outcome.kind === 'transient_error') {
    // A transient failure cannot authorize the page or confirm sign-out.
    throw new SessionCheckUnavailableError(outcome.error)
  }

  const { auth } = useAuthStore.getState()
  if (!auth.user || !auth.accessToken) {
    throw redirect({
      to: '/sign-in',
      search: { redirect: locationHref },
    })
  }
}
