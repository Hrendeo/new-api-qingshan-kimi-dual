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
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'
import { useThemeCustomization } from '@/context/theme-customization-provider'
import { useSystemConfig } from '@/hooks/use-system-config'

import '@/styles/brand-pages.css'
import { brandAuthCopy } from './brand-auth.locale'
import { StudioAuthLayout } from './studio-auth-layout'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  const { i18n, t } = useTranslation()
  const { systemName, logo, loading } = useSystemConfig()
  const { customization } = useThemeCustomization()
  const preset = customization.preset as string
  const language = (i18n.resolvedLanguage || i18n.language).toLowerCase()
  const copy = language.startsWith('zh') ? brandAuthCopy.zh : brandAuthCopy.en
  const branded =
    preset === 'porcelain-rose' ||
    preset === 'nocturne-jade' ||
    preset === 'atelier-ink'

  if (
    preset === 'aurora-studio' ||
    preset === 'rose-cloud' ||
    preset === 'aurora-white-pro' ||
    preset === 'orbit-pro'
  ) {
    return (
      <StudioAuthLayout
        preset={preset}
        systemName={systemName}
        logo={logo}
        loading={loading}
      >
        {children}
      </StudioAuthLayout>
    )
  }

  return (
    <div
      className={`relative grid h-svh max-w-none${branded ? ' brand-auth-layout' : ''}`}
      data-theme-preset={branded ? preset : undefined}
    >
      <Link
        to='/'
        className='absolute top-4 left-4 z-10 flex items-center gap-2 transition-opacity hover:opacity-80 sm:top-8 sm:left-8'
      >
        <div className='relative h-8 w-8'>
          {loading ? (
            <Skeleton className='absolute inset-0 rounded-full' />
          ) : (
            <img
              src={logo}
              alt={t('Logo')}
              className='h-8 w-8 rounded-full object-cover'
            />
          )}
        </div>
        {loading ? (
          <Skeleton className='h-6 w-24' />
        ) : (
          <h1 className='text-xl font-medium'>{systemName}</h1>
        )}
      </Link>
      {branded && (
        <aside className='brand-auth-aside'>
          <span>{copy.eyebrow}</span>
          <h2>{copy.title}</h2>
          <p>{copy.body}</p>
          <i aria-hidden='true' />
        </aside>
      )}
      <div className='container flex items-center pt-16 sm:pt-0'>
        <div className='mx-auto flex w-full flex-col justify-center space-y-2 px-4 py-8 sm:w-[480px] sm:p-8'>
          {children}
        </div>
      </div>
    </div>
  )
}
