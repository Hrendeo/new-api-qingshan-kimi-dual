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
export const AUTH_SECTION_META = {
  basicAuth: { id: 'basic-auth', titleKey: 'Basic Authentication' },
  oauth: { id: 'oauth', titleKey: 'OAuth Integrations' },
  passkey: { id: 'passkey', titleKey: 'Passkey Authentication' },
  botProtection: { id: 'bot-protection', titleKey: 'Bot Protection' },
  customOauth: { id: 'custom-oauth', titleKey: 'Custom OAuth' },
} as const

export type AuthSectionId =
  (typeof AUTH_SECTION_META)[keyof typeof AUTH_SECTION_META]['id']
export const AUTH_SECTION_IDS = Object.values(AUTH_SECTION_META).map(
  (section) => section.id
) as [AuthSectionId, ...AuthSectionId[]]
export const AUTH_DEFAULT_SECTION = AUTH_SECTION_META.basicAuth.id

export function getAuthSectionNavItems(
  t: TFunction,
  badges?: Partial<Record<AuthSectionId, string>>
) {
  return Object.values(AUTH_SECTION_META).map((section) => ({
    title: t(section.titleKey),
    url: `/system-settings/auth/${section.id}`,
    badge: badges?.[section.id],
  }))
}
