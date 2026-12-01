import {
  ArrowUpRight,
  KeyRound,
  Layers3,
  ChartNoAxesCombined,
  Sparkles,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import {
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'

import { StudioActions, type StudioPageProps } from './studio-shared'

export function ServiceCollection() {
  const { t } = useTranslation()
  const items = [
    {
      icon: Layers3,
      title: t('Studio home · A place for your services'),
      description: t(
        'Studio home · Compare available models and pricing before you make your next connection.'
      ),
      label: t('Studio home · Browse the catalogue'),
    },
    {
      icon: KeyRound,
      title: t('Studio home · Access, thoughtfully organised'),
      description: t(
        'Studio home · Keep your access keys and their permissions together in your own workspace.'
      ),
      label: t('Studio home · Manage your access'),
    },
    {
      icon: ChartNoAxesCombined,
      title: t('Studio home · Make room for clarity'),
      description: t(
        'Studio home · Review usage and account activity with the details that matter to your work.'
      ),
      label: t('Studio home · Understand your activity'),
    },
  ]
  return (
    <div className='studio-services'>
      {items.map((item, index) => (
        <Card className='studio-service' key={item.title}>
          <CardHeader>
            <div className='studio-service-top'>
              <span className='studio-icon'>
                <item.icon aria-hidden='true' />
              </span>
              <span className='studio-number'>0{index + 1}</span>
            </div>
            <CardTitle>{item.title}</CardTitle>
            <CardDescription>{item.description}</CardDescription>
            <p className='studio-service-caption'>
              {item.label}
              <ArrowUpRight aria-hidden='true' />
            </p>
          </CardHeader>
        </Card>
      ))}
    </div>
  )
}

export function StudioClosing(props: StudioPageProps) {
  const { t } = useTranslation()
  return (
    <section className='studio-closing'>
      <div>
        <Badge variant='outline'>
          <Sparkles aria-hidden='true' />
          {t('Studio home · Your next chapter')}
        </Badge>
        <h2>{t('Studio home · Good work starts with a clear space.')}</h2>
        <p>
          {t(
            'Studio home · One place to return to. More room to move forward.'
          )}
        </p>
      </div>
      <StudioActions
        isAuthenticated={props.isAuthenticated}
        canRegister={props.canRegister}
      />
    </section>
  )
}
