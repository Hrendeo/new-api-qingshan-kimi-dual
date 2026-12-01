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
export const POLICY_SECTION_META = {
  routing: { id: 'routing', titleKey: 'Sessions and retries' },
  health: { id: 'health', titleKey: 'Channel health' },
} as const

export type PolicySectionId =
  (typeof POLICY_SECTION_META)[keyof typeof POLICY_SECTION_META]['id']
export const POLICY_SECTION_IDS = Object.values(POLICY_SECTION_META).map(
  (section) => section.id
) as [PolicySectionId, ...PolicySectionId[]]
export const POLICY_DEFAULT_SECTION = POLICY_SECTION_META.routing.id

export function getPolicySectionNavItems(
  t: TFunction,
  badges?: Partial<Record<PolicySectionId, string>>
) {
  return Object.values(POLICY_SECTION_META).map((section) => ({
    title: t(section.titleKey),
    url: `/system-settings/request-policies/${section.id}`,
    badge: badges?.[section.id],
  }))
}
