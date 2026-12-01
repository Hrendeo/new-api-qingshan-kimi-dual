import { useRouter } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { GeneralError } from '@/features/errors/general-error'
import { SessionCheckUnavailableError } from '@/lib/auth-route'

export function SessionCheckError(props: { error: unknown }) {
  const { t } = useTranslation()
  const router = useRouter()
  const [retrying, setRetrying] = useState(false)

  if (!(props.error instanceof SessionCheckUnavailableError)) {
    return <GeneralError error={props.error} />
  }

  const retry = async () => {
    setRetrying(true)
    try {
      await router.invalidate()
    } finally {
      setRetrying(false)
    }
  }

  return (
    <main className='flex min-h-svh flex-col items-center justify-center gap-4 px-6 text-center'>
      <h1 className='text-xl font-semibold'>
        {t('Unable to verify your session. Please retry shortly.')}
      </h1>
      <p role='status' className='text-muted-foreground max-w-md text-sm'>
        {props.error.status === 429
          ? t('Too many requests')
          : t('Request failed')}
        {' · '}
        {t('Please wait a moment before trying again.')}
      </p>
      <Button disabled={retrying} onClick={retry}>
        {t('Retry')}
      </Button>
    </main>
  )
}
