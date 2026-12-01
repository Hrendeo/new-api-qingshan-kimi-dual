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
export const CONTENT_SECTION_META = {
  dashboard: { id: 'dashboard', titleKey: 'Data Dashboard' },
  announcements: { id: 'announcements', titleKey: 'Announcements' },
  apiInfo: { id: 'api-info', titleKey: 'API Addresses' },
  faq: { id: 'faq', titleKey: 'FAQ' },
  uptimeKuma: { id: 'uptime-kuma', titleKey: 'Uptime Kuma' },
  chat: { id: 'chat', titleKey: 'Chat Presets' },
  drawing: { id: 'drawing', titleKey: 'Drawing' },
} as const

export type ContentSectionId =
  (typeof CONTENT_SECTION_META)[keyof typeof CONTENT_SECTION_META]['id']
export const CONTENT_SECTION_IDS = Object.values(CONTENT_SECTION_META).map(
  (section) => section.id
) as [ContentSectionId, ...ContentSectionId[]]
export const CONTENT_DEFAULT_SECTION = CONTENT_SECTION_META.dashboard.id

export function getContentSectionNavItems(
  t: TFunction,
  badges?: Partial<Record<ContentSectionId, string>>
) {
  return Object.values(CONTENT_SECTION_META).map((section) => ({
    title: t(section.titleKey),
    url: `/system-settings/content/${section.id}`,
    badge: badges?.[section.id],
  }))
}
