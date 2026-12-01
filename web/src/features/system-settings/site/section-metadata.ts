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
export const SITE_SECTION_META = {
  systemInfo: { id: 'system-info', titleKey: 'System Information' },
  notice: { id: 'notice', titleKey: 'System Notice' },
  headerNavigation: { id: 'header-navigation', titleKey: 'Header navigation' },
  sidebarModules: { id: 'sidebar-modules', titleKey: 'Sidebar modules' },
  theme: { id: 'theme', titleKey: 'Site theme' },
  contact: { id: 'contact', titleKey: 'Contact support' },
} as const

export type SiteSectionId =
  (typeof SITE_SECTION_META)[keyof typeof SITE_SECTION_META]['id']
export const SITE_SECTION_IDS = Object.values(SITE_SECTION_META).map(
  (section) => section.id
) as [SiteSectionId, ...SiteSectionId[]]
export const SITE_DEFAULT_SECTION = SITE_SECTION_META.systemInfo.id

export function getSiteSectionNavItems(
  t: TFunction,
  badges?: Partial<Record<SiteSectionId, string>>
) {
  return Object.values(SITE_SECTION_META).map((section) => ({
    title: t(section.titleKey),
    url: `/system-settings/site/${section.id}`,
    badge: badges?.[section.id],
  }))
}
