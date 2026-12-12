type PublicPayload<T> = { success: boolean; message?: string; data?: T }

declare global {
  interface Window {
    newApiPublicBoot?: {
      status?: Promise<PublicPayload<Record<string, unknown>> | null>
      home?: Promise<PublicPayload<string> | null>
    }
  }
}

// Consume the same public response that paints the standalone homepage preview.
export function takePublicBoot<K extends 'status' | 'home'>(key: K) {
  const state = typeof window !== 'undefined' && window.newApiPublicBoot
  if (!state) return
  const value = state[key]
  delete state[key]
  return value
}
