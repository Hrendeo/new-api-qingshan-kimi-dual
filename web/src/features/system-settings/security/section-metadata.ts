/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import type { TFunction } from 'i18next'

// Route-safe metadata: no page, component, or runtime dependencies.
export const SECURITY_SECTION_META = {
  rateLimit: { id: 'rate-limit', titleKey: 'Rate Limiting' },
  ssrf: { id: 'ssrf', titleKey: 'SSRF Protection' },
  tokenLimits: { id: 'token-limits', titleKey: 'Token Limits' },
} as const

export type SecuritySectionId =
  (typeof SECURITY_SECTION_META)[keyof typeof SECURITY_SECTION_META]['id']
export const SECURITY_SECTION_IDS = Object.values(SECURITY_SECTION_META).map(
  (section) => section.id
) as [SecuritySectionId, ...SecuritySectionId[]]
export const SECURITY_DEFAULT_SECTION = SECURITY_SECTION_META.rateLimit.id

export function getSecuritySectionNavItems(
  t: TFunction,
  badges?: Partial<Record<SecuritySectionId, string>>
) {
  return Object.values(SECURITY_SECTION_META).map((section) => ({
    title: t(section.titleKey),
    url: `/system-settings/security/${section.id}`,
    badge: badges?.[section.id],
  }))
}
