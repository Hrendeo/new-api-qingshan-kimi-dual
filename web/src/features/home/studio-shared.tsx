import { Link } from '@tanstack/react-router'
import { ArrowRight, ArrowUpRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

export type StudioPageProps = {
  isAuthenticated: boolean
  canRegister: boolean
  systemName: string
  logo: string
}

export function StudioActions(
  props: Pick<StudioPageProps, 'isAuthenticated' | 'canRegister'>
) {
  const { t } = useTranslation()
  return (
    <div className='studio-actions'>
      <Button
        role='link'
        className='studio-primary'
        size='lg'
        render={<Link to={props.isAuthenticated ? '/dashboard' : '/sign-in'} />}
      >
        {props.isAuthenticated
          ? t('Studio home · Enter your workspace')
          : t('Studio home · Sign in to begin')}
        <ArrowRight aria-hidden='true' />
      </Button>
      <Button
        role='link'
        className='studio-secondary'
        size='lg'
        variant='outline'
        render={<Link to='/pricing' />}
      >
        {t('Studio home · Explore services')}
        <ArrowUpRight aria-hidden='true' />
      </Button>
      {!props.isAuthenticated && props.canRegister && (
        <Link className='studio-register' to='/sign-up'>
          {t('Studio home · Create your account')}
          <ArrowUpRight aria-hidden='true' />
        </Link>
      )}
    </div>
  )
}

export function StudioBrand(
  props: Pick<StudioPageProps, 'systemName' | 'logo'>
) {
  return (
    <div className='studio-brand'>
      {props.logo && (
        <img src={props.logo} alt='' width='24' height='24' decoding='async' />
      )}
      <span>{props.systemName}</span>
    </div>
  )
}
