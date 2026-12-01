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
export const MODELS_SECTION_META = {
  global: { id: 'global', titleKey: 'Global Model Configuration' },
  gemini: { id: 'gemini', titleKey: 'Gemini' },
  claude: { id: 'claude', titleKey: 'Claude' },
  grok: { id: 'grok', titleKey: 'Grok' },
  modelDeployment: { id: 'model-deployment', titleKey: 'Model Deployment' },
} as const

export type ModelSectionId =
  (typeof MODELS_SECTION_META)[keyof typeof MODELS_SECTION_META]['id']
export const MODELS_SECTION_IDS = Object.values(MODELS_SECTION_META).map(
  (section) => section.id
) as [ModelSectionId, ...ModelSectionId[]]
export const MODELS_DEFAULT_SECTION = MODELS_SECTION_META.global.id

export function getModelsSectionNavItems(
  t: TFunction,
  badges?: Partial<Record<ModelSectionId, string>>
) {
  return Object.values(MODELS_SECTION_META).map((section) => ({
    title: t(section.titleKey),
    url: `/system-settings/models/${section.id}`,
    badge: badges?.[section.id],
  }))
}
