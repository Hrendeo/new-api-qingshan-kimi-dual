import { lazy } from 'react'
import { Footer } from '@/components/layout/components/footer'
import { PublicLayout } from '@/components/layout/components/public-layout'
import { useThemeCustomization } from '@/context/theme-customization-provider'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'

import '@/styles/studio-home.css'
import { AuroraHome } from './aurora-home'
import { OrbitHome } from './orbit-home'
import { RoseCloudHome } from './rose-cloud-home'

const AuroraProHome = lazy(() => import('./aurora-pro-home'))

export default function StudioHome(props: { isAuthenticated: boolean }) {
  const { customization } = useThemeCustomization()
  const { systemName, logo } = useSystemConfig()
  const { status } = useStatus()
  const pageProps = {
    isAuthenticated: props.isAuthenticated,
    systemName,
    logo,
    canRegister:
      Boolean(status) &&
      !status?.self_use_mode_enabled &&
      status?.register_enabled !== false,
  }
  const preset = customization.preset as string
  return (
    <div className={`studio-site studio-site-${preset}`}>
      <PublicLayout
        showMainContainer={false}
        headerProps={{ className: 'studio-public-header' }}
      >
        <main className={preset === 'aurora-white-pro' ? 'aurora-pro-home' : 'studio-home'}>
          {preset === 'aurora-white-pro' && <AuroraProHome {...pageProps} />}
          {preset === 'aurora-studio' && <AuroraHome {...pageProps} />}
          {preset === 'rose-cloud' && <RoseCloudHome {...pageProps} />}
          {preset === 'orbit-pro' && <OrbitHome {...pageProps} />}
        </main>
        {preset === 'aurora-white-pro' ? (
          <div className='aurora-pro-footer' data-site-name={systemName}>
            <Footer />
          </div>
        ) : <Footer />}
      </PublicLayout>
    </div>
  )
}
