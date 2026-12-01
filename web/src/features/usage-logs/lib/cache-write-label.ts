import type { LogOtherData } from '../types'

/** A partial TTL breakdown labels only the tokens expressly assigned that TTL. */
export function cacheWriteLabel(
  other: LogOtherData | null,
  total: number,
  options?: { hideOneHour?: boolean }
): string {
  const fiveMinutes = other?.cache_creation_tokens_5m || 0
  const oneHour = other?.cache_creation_tokens_1h || 0
  const parts: string[] = []
  if (fiveMinutes > 0) parts.push(`5m ↑ ${fiveMinutes.toLocaleString()}`)
  if (oneHour > 0 && (fiveMinutes > 0 || !options?.hideOneHour)) {
    parts.push(`1h ↑ ${oneHour.toLocaleString()}`)
  }
  return parts.length ? parts.join(' · ') : `↑ ${total.toLocaleString()}`
}
