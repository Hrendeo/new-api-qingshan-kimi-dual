import { Mail, MessageCircle, Phone, Headphones } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { contactTypeLabels, type SiteContactConfig } from '@/lib/site-contact'

export default function ContactSupportDialog({
  config,
  open,
  onOpenChange,
}: {
  config: SiteContactConfig
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('Contact support')}
      description={t(
        'A little help, whenever you need it. Choose a contact below.'
      )}
      contentClassName='sm:max-w-xl'
    >
      <div className='grid gap-3 sm:grid-cols-2'>
        {config.items.map((item) => {
          const Icon = {
            wechat: MessageCircle,
            email: Mail,
            phone: Phone,
            other: Headphones,
          }[item.type]
          return (
            <article
              key={item.id}
              className='bg-muted/20 border-border/70 min-w-0 rounded-2xl border p-4'
            >
              <div className='mb-4 flex items-center gap-3'>
                <span className='bg-background text-primary rounded-xl border p-2'>
                  <Icon className='size-4' />
                </span>
                <h3 className='text-sm font-semibold'>
                  {item.label || t(contactTypeLabels[item.type])}
                </h3>
              </div>
              {item.imageUrl && (
                <img
                  src={item.imageUrl}
                  alt={t('Contact QR code')}
                  loading='lazy'
                  width='240'
                  height='240'
                  className='mx-auto mb-3 aspect-square w-full max-w-48 rounded-lg bg-white object-contain p-2'
                />
              )}
              {item.value && (
                <CopyButton
                  value={item.value}
                  size='sm'
                  variant='outline'
                  aria-label={`${t('Copy to clipboard')}: ${item.value}`}
                  className='h-auto min-h-10 w-full justify-start py-2 text-left whitespace-normal'
                >
                  <span className='min-w-0 break-all'>{item.value}</span>
                </CopyButton>
              )}
            </article>
          )
        })}
      </div>
    </Dialog>
  )
}
