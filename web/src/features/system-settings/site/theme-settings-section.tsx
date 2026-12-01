import { zodResolver } from '@hookform/resolvers/zod'
import { Check, Eye, RotateCcw } from 'lucide-react'
import { useEffect } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { useThemeCustomization } from '@/context/theme-customization-provider'
import { useTheme } from '@/context/theme-provider'
import { useSiteThemePreviewScope } from '@/hooks/use-site-theme-preview'
import { parseSiteTheme } from '@/lib/site-theme'
import {
  DEFAULT_SITE_THEME,
  THEME_PRESETS,
  THEME_FONT_OPTIONS,
  type SiteThemeDefaults,
} from '@/lib/theme-customization'
import { cn } from '@/lib/utils'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { SettingsForm } from '../components/settings-form-layout'
import { SettingsSection } from '../components/settings-section'
import { useSystemOptions } from '../hooks/use-system-options'
import { useUpdateOption } from '../hooks/use-update-option'

const CONFIG_KEY = 'SiteThemeConfig'
const themeSchema = z.object({
  preset: z.enum(THEME_PRESETS.map((preset) => preset.value)),
  mode: z.enum(['light', 'dark', 'system']),
  language: z.enum(['zh-CN', 'en']),
  font: z.enum(THEME_FONT_OPTIONS.map((font) => font.value)),
})

const SHOWCASE = [
  {
    id: 'default',
    label: 'Default',
    description: 'Familiar and flexible',
    paper: '#f5f7fb',
    ink: '#425a8a',
    tone: '#dce5f5',
  },
  {
    id: 'porcelain-rose',
    label: 'Porcelain Rose',
    description: 'Soft porcelain, quiet rose',
    paper: '#fff7f6',
    ink: '#a95470',
    tone: '#efd8df',
  },
  {
    id: 'nocturne-jade',
    label: 'Nocturne Jade',
    description: 'Precise lines, luminous jade',
    paper: '#f0f7f4',
    ink: '#176c5b',
    tone: '#cce3d9',
  },
  {
    id: 'atelier-ink',
    label: 'Atelier Ink',
    description: 'Editorial rhythm, warm ink',
    paper: '#f4efe5',
    ink: '#78613c',
    tone: '#e3d7bf',
  },
  {
    id: 'aurora-studio',
    label: 'Aurora Studio',
    description: 'Airy canvas, focused workspace',
    paper: '#d9eefb',
    ink: '#6c8beb',
    tone: '#d9eefb',
  },
  {
    id: 'rose-cloud',
    label: 'Rose Cloud',
    description: 'Soft collage, thoughtful details',
    paper: '#ffe7eb',
    ink: '#db759e',
    tone: '#ffe7eb',
  },
  {
    id: 'orbit-pro',
    label: 'Orbit Pro',
    description: 'Orbital rhythm, confident clarity',
    paper: '#4b3c74',
    ink: '#bba4ff',
    tone: '#4b3c74',
  },
  {
    id: 'aurora-white-pro',
    label: 'Aurora White Pro',
    description: 'Violet accents on a pearl canvas',
    paper: '#fbfaff',
    ink: '#6658d8',
    tone: '#e9e5ff',
  },
] as const

const FONT_OPTIONS = THEME_FONT_OPTIONS

function StudioThumbnail(props: { item: (typeof SHOWCASE)[number] }) {
  const item = props.item
  if (item.id === 'aurora-studio' || item.id === 'aurora-white-pro') {
    return (
      <>
        <rect
          x='20'
          y='30'
          width='220'
          height='105'
          rx='24'
          fill='white'
          opacity='.75'
        />
        <path d='M76 53h108m-90 12h72' stroke={item.ink} strokeWidth='5' />
        <rect x='104' y='79' width='52' height='13' rx='6' fill={item.ink} />
        <rect x='48' y='104' width='164' height='26' rx='9' fill={item.tone} />
        <path
          d='M61 121l25-8 21 5 27-11 27 6 34-5'
          fill='none'
          stroke={item.ink}
          strokeWidth='2'
        />
      </>
    )
  }
  if (item.id === 'rose-cloud') {
    return (
      <>
        <path
          d='M20 53h91m-91 13h71m-71 13h82'
          stroke={item.ink}
          strokeWidth='5'
        />
        <rect x='20' y='102' width='62' height='19' rx='9' fill={item.ink} />
        <rect
          x='147'
          y='34'
          width='81'
          height='74'
          rx='20'
          fill='white'
          opacity='.8'
          transform='rotate(8 187 71)'
        />
        <rect x='132' y='83' width='70' height='50' rx='16' fill={item.ink} />
        <circle cx='189' cy='64' r='15' fill={item.tone} />
        <path d='M147 103h39m-39 9h26' stroke='white' strokeWidth='3' />
      </>
    )
  }
  if (item.id === 'orbit-pro') {
    return (
      <>
        <rect x='16' y='30' width='228' height='107' rx='20' fill='#272139' />
        <path
          d='M31 51h91m-91 13h71m-71 13h82'
          stroke='white'
          strokeWidth='5'
        />
        <rect x='31' y='102' width='62' height='17' rx='8' fill={item.ink} />
        <circle cx='185' cy='83' r='36' fill='none' stroke={item.ink} />
        <ellipse
          cx='185'
          cy='83'
          rx='48'
          ry='19'
          transform='rotate(-35 185 83)'
          fill='none'
          stroke={item.ink}
        />
        <circle cx='185' cy='83' r='13' fill={item.ink} />
      </>
    )
  }
  return null
}

function ThemeThumbnail(props: { item: (typeof SHOWCASE)[number] }) {
  const item = props.item
  return (
    <svg
      viewBox='0 0 260 154'
      className='size-auto h-auto w-full'
      aria-hidden='true'
    >
      <rect width='260' height='154' rx='8' fill={item.paper} />
      <rect x='14' y='12' width='18' height='5' rx='2' fill={item.ink} />
      <path d='M190 14h14m8 0h10m8 0h14' stroke={item.ink} opacity='.4' />
      <StudioThumbnail item={item} />
      {item.id === 'nocturne-jade' ? (
        <>
          <rect
            x='15'
            y='35'
            width='105'
            height='100'
            fill='none'
            stroke={item.ink}
            opacity='.25'
          />
          <ellipse
            cx='67'
            cy='85'
            rx='40'
            ry='19'
            transform='rotate(-35 67 85)'
            fill='none'
            stroke={item.ink}
          />
          <ellipse
            cx='67'
            cy='85'
            rx='40'
            ry='19'
            transform='rotate(35 67 85)'
            fill='none'
            stroke={item.ink}
            opacity='.5'
          />
          <rect x='57' y='75' width='20' height='20' fill={item.ink} />
          <path
            d='M137 51h82m-82 12h66m-66 19h91m-91 7h78'
            stroke={item.ink}
            strokeWidth='4'
          />
          <rect x='137' y='111' width='54' height='15' fill={item.ink} />
        </>
      ) : (
        <>
          <path
            visibility={
              item.id === 'default' ||
              item.id === 'porcelain-rose' ||
              item.id === 'atelier-ink'
                ? 'visible'
                : 'hidden'
            }
            d='M22 53h95m-95 13h77'
            stroke={item.ink}
            strokeWidth={item.id === 'atelier-ink' ? '3' : '5'}
          />
          <path
            visibility={
              item.id === 'default' ||
              item.id === 'porcelain-rose' ||
              item.id === 'atelier-ink'
                ? 'visible'
                : 'hidden'
            }
            d='M22 87h91m-91 7h77'
            stroke={item.ink}
            opacity='.3'
            strokeWidth='3'
          />
          <rect
            visibility={
              item.id === 'default' ||
              item.id === 'porcelain-rose' ||
              item.id === 'atelier-ink'
                ? 'visible'
                : 'hidden'
            }
            x='22'
            y='111'
            width='56'
            height='16'
            rx={item.id === 'porcelain-rose' ? 8 : 2}
            fill={item.ink}
          />
          {item.id === 'porcelain-rose' && (
            <>
              <circle
                cx='190'
                cy='82'
                r='40'
                fill='none'
                stroke={item.ink}
                opacity='.3'
              />
              <circle cx='190' cy='82' r='29' fill={item.tone} />
              <path
                d='M190 59c7 16 17 22 25 23-15 6-21 15-25 25-5-12-11-20-25-25 15-5 21-13 25-23'
                fill={item.ink}
                opacity='.65'
              />
            </>
          )}
          {item.id === 'atelier-ink' && (
            <>
              <rect x='160' y='39' width='65' height='99' fill={item.tone} />
              <rect
                x='154'
                y='31'
                width='65'
                height='99'
                fill={item.paper}
                stroke={item.ink}
                opacity='.7'
              />
              <path
                d='M170 49h29m-29 12h20m-20 18h29m-29 12h20'
                stroke={item.ink}
                strokeWidth='2'
              />
              <circle
                cx='217'
                cy='119'
                r='12'
                fill={item.paper}
                stroke={item.ink}
              />
            </>
          )}
          {item.id === 'default' && (
            <>
              <rect
                x='143'
                y='37'
                width='98'
                height='92'
                rx='7'
                fill={item.tone}
              />
              <rect
                x='152'
                y='47'
                width='79'
                height='16'
                rx='3'
                fill={item.paper}
              />
              <path
                d='M154 110l14-20 13 9 17-26 15 11 16-14'
                fill='none'
                stroke={item.ink}
                strokeWidth='3'
              />
            </>
          )}
        </>
      )}
    </svg>
  )
}

export function ThemeSettingsSection() {
  useSiteThemePreviewScope()
  const { t, i18n } = useTranslation()
  const options = useSystemOptions()
  const updateOption = useUpdateOption()
  const { setPreset, setFont, resetSitePreview } = useThemeCustomization()
  const { setTheme, resetTheme } = useTheme()
  const setConfig = useSystemConfigStore((state) => state.setConfig)
  const storedValue = options.data?.data.find(
    (option) => option.key === CONFIG_KEY
  )?.value
  const form = useForm<SiteThemeDefaults>({
    resolver: zodResolver(themeSchema),
    defaultValues: DEFAULT_SITE_THEME,
  })
  const selectedPreset = form.watch('preset')
  const selectedFont = form.watch('font')
  const busy = options.isPending || updateOption.isPending

  useEffect(() => {
    if (options.isSuccess && !form.formState.isDirty) {
      form.reset(parseSiteTheme(storedValue))
    }
  }, [storedValue, options.isSuccess, form])

  const preview = (values: SiteThemeDefaults) => {
    setPreset(values.preset)
    setFont(values.font)
    setTheme(values.mode)
  }

  const restorePreview = () => {
    resetSitePreview()
    resetTheme()
  }

  const save = async (values: SiteThemeDefaults) => {
    form.clearErrors('root')
    try {
      await updateOption.mutateAsync({
        key: CONFIG_KEY,
        value: JSON.stringify(values),
      })
      setConfig({ siteTheme: values })
      restorePreview()
      await i18n.changeLanguage(values.language === 'zh-CN' ? 'zhCN' : 'en')
      form.reset(values)
    } catch {
      form.setError('root', {
        message: t(
          'The theme was not saved. Your site defaults have not changed. Please try again.'
        ),
      })
    }
  }

  return (
    <SettingsSection title={t('Site theme')}>
      <p className='text-muted-foreground max-w-3xl text-sm leading-relaxed'>
        {t(
          'The saved site theme applies to every visitor. Refreshing restores the latest published appearance.'
        )}
      </p>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(save)}>
          <fieldset
            disabled={busy || options.isError}
            className='min-w-0 space-y-4'
          >
            <legend className='mb-3 text-sm font-semibold'>
              {t('Theme collection')}
            </legend>
            <div className='grid gap-3 sm:grid-cols-2 xl:grid-cols-4'>
              {SHOWCASE.map((item) => (
                <Button
                  key={item.id}
                  type='button'
                  variant='outline'
                  aria-label={t(item.label)}
                  aria-pressed={selectedPreset === item.id}
                  onClick={() =>
                    form.setValue('preset', item.id, {
                      shouldDirty: true,
                      shouldValidate: true,
                    })
                  }
                  className={cn(
                    'h-auto min-w-0 flex-col items-stretch gap-0 overflow-hidden rounded-xl p-2 text-left whitespace-normal transition-shadow',
                    selectedPreset === item.id &&
                      'border-primary ring-primary/20 ring-2'
                  )}
                >
                  <ThemeThumbnail item={item} />
                  <span className='mt-3 flex items-center justify-between gap-2 px-1 text-sm font-semibold'>
                    {t(item.label)}
                    {selectedPreset === item.id && (
                      <Check
                        className='text-primary size-4'
                        aria-hidden='true'
                      />
                    )}
                  </span>
                  <span className='text-muted-foreground px-1 pt-1 pb-2 text-xs leading-relaxed'>
                    {t(item.description)}
                  </span>
                </Button>
              ))}
            </div>
          </fieldset>
          <FormField
            control={form.control}
            name='preset'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('All themes')}</FormLabel>
                <Select
                  value={field.value}
                  disabled={busy || options.isError}
                  onValueChange={(value) => value && field.onChange(value)}
                >
                  <FormControl>
                    <SelectTrigger className='w-full'>
                      <SelectValue>
                        {t(
                          THEME_PRESETS.find(
                            (preset) => preset.value === field.value
                          )?.name ?? 'Default'
                        )}
                      </SelectValue>
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent>
                    {THEME_PRESETS.map((preset) => (
                      <SelectItem key={preset.value} value={preset.value}>
                        {t(preset.name)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <FormDescription>
                  {t(
                    'Original presets and the new collection are all kept here.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name='mode'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Default appearance')}</FormLabel>
                <Select
                  value={field.value}
                  disabled={busy || options.isError}
                  onValueChange={(value) => value && field.onChange(value)}
                >
                  <FormControl>
                    <SelectTrigger className='w-full'>
                      <SelectValue>
                        {t(
                          {
                            light: 'Light',
                            dark: 'Dark',
                            system: 'Follow device',
                          }[field.value]
                        )}
                      </SelectValue>
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent>
                    <SelectItem value='light'>{t('Light')}</SelectItem>
                    <SelectItem value='dark'>{t('Dark')}</SelectItem>
                    <SelectItem value='system'>{t('Follow device')}</SelectItem>
                  </SelectContent>
                </Select>
                <FormDescription>
                  {t(
                    'Light is the initial default. Automatic follows the visitor device.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name='language'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Default language')}</FormLabel>
                <Select
                  value={field.value}
                  disabled={busy || options.isError}
                  onValueChange={(value) => value && field.onChange(value)}
                >
                  <FormControl>
                    <SelectTrigger className='w-full'>
                      <SelectValue>
                        {t(
                          field.value === 'zh-CN'
                            ? 'Simplified Chinese'
                            : 'English'
                        )}
                      </SelectValue>
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent>
                    <SelectItem value='zh-CN'>
                      {t('Simplified Chinese')}
                    </SelectItem>
                    <SelectItem value='en'>{t('English')}</SelectItem>
                  </SelectContent>
                </Select>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name='font'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Default font')}</FormLabel>
                <Select
                  value={field.value}
                  disabled={busy || options.isError}
                  onValueChange={(value) => value && field.onChange(value)}
                >
                  <FormControl>
                    <SelectTrigger className='w-full'>
                      <SelectValue>
                        {t(
                          FONT_OPTIONS.find(
                            (font) => font.value === field.value
                          )?.label ?? 'Follow theme font'
                        )}
                      </SelectValue>
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent>
                    {FONT_OPTIONS.map((font) => (
                      <SelectItem key={font.value} value={font.value}>
                        {t(font.label)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <FormDescription>
                  {t(
                    'Chinese typefaces use local fonts with a system fallback when unavailable. No large font download is required.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <div className='bg-muted/25 border-border/70 grid gap-4 rounded-xl border p-5 sm:grid-cols-2'>
            <div>
              <p className='text-muted-foreground text-xs'>
                {t('Typography preview')}
              </p>
              <p
                className='mt-3 text-xl leading-relaxed'
                style={{
                  fontFamily: FONT_OPTIONS.find(
                    (font) => font.value === selectedFont
                  )?.family,
                }}
              >
                {t('A clear view. A quieter rhythm.')}
                <br />
                <span className='text-muted-foreground text-base'>
                  Aa 0123456789 · 你好，世界
                </span>
              </p>
            </div>
            <p className='text-muted-foreground self-center text-xs leading-6'>
              {t(
                'Preview is temporary in this tab. Saving publishes the theme to everyone and replaces active previews.'
              )}
            </p>
          </div>
          {options.isPending && (
            <p role='status' className='text-muted-foreground text-sm'>
              {t('Loading site theme...')}
            </p>
          )}
          {options.isError && (
            <div role='alert' className='text-destructive text-sm'>
              {t(
                'Site settings could not be loaded. Please retry before saving.'
              )}{' '}
              <Button
                type='button'
                variant='outline'
                size='sm'
                onClick={() => void options.refetch()}
              >
                {t('Retry')}
              </Button>
            </div>
          )}
          {form.formState.errors.root && (
            <p role='alert' className='text-destructive text-sm'>
              {form.formState.errors.root.message}
            </p>
          )}
          <div className='flex flex-wrap items-center justify-end gap-2 border-t pt-5'>
            <Button
              type='button'
              variant='ghost'
              disabled={busy}
              onClick={restorePreview}
            >
              <RotateCcw aria-hidden='true' />
              {t('Restore preview')}
            </Button>
            <Button
              type='button'
              variant='outline'
              disabled={busy || options.isError}
              onClick={form.handleSubmit(preview)}
            >
              <Eye aria-hidden='true' />
              {t('Preview in this browser')}
            </Button>
            <Button type='submit' disabled={busy || options.isError}>
              {updateOption.isPending ? t('Saving...') : t('Save site theme')}
            </Button>
          </div>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
