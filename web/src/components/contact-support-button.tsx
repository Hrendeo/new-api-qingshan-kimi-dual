import { Headphones } from 'lucide-react'
import { lazy, Suspense, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { useStatus } from '@/hooks/use-status'
import { parseSiteContact } from '@/lib/site-contact'

const ContactSupportDialog = lazy(() => import('./contact-support-dialog'))

export function ContactSupportButton() {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const { status } = useStatus()
  const config = parseSiteContact(status?.site_contact_config)
  if (!config.enabled || !config.items.length) return null
  return (
    <>
      <Button
        variant='ghost'
        size='icon'
        title={t('Contact support')}
        aria-label={t('Contact support')}
        onClick={() => setOpen(true)}
      >
        <Headphones className='size-4' />
      </Button>
      {open && (
        <Suspense fallback={null}>
          <ContactSupportDialog
            open={open}
            onOpenChange={setOpen}
            config={config}
          />
        </Suspense>
      )}
    </>
  )
}
