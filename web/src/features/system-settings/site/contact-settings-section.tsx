import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { Plus, Trash2, Upload } from 'lucide-react'
import { useEffect } from 'react'
import { useFieldArray, useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Form } from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'
import {
  contactTypes,
  contactTypeLabels,
  emptySiteContact,
  parseSiteContact,
  siteContactSchema,
  type SiteContactConfig,
} from '@/lib/site-contact'

import {
  SettingsForm,
  SettingsSwitchField,
} from '../components/settings-form-layout'
import { SettingsSection } from '../components/settings-section'
import { useSystemOptions } from '../hooks/use-system-options'
import { useUpdateOption } from '../hooks/use-update-option'

export function ContactSettingsSection() {
  const { t } = useTranslation()
  const options = useSystemOptions()
  const update = useUpdateOption()
  const form = useForm<SiteContactConfig>({
    resolver: zodResolver(siteContactSchema),
    defaultValues: emptySiteContact,
  })
  const { fields, append, remove } = useFieldArray({
    control: form.control,
    name: 'items',
    keyName: 'fieldKey',
  })
  const stored = options.data?.data.find(
    (option) => option.key === 'SiteContactConfig'
  )?.value
  useEffect(() => {
    if (options.isSuccess && !form.formState.isDirty) {
      form.reset(parseSiteContact(stored))
    }
  }, [stored, options.isSuccess, form])
  const upload = useMutation({
    mutationFn: async ({ file }: { file: File; id: string }) => {
      if (
        !['image/png', 'image/jpeg', 'image/webp'].includes(file.type) ||
        file.size > 2 * 1024 * 1024
      ) {
        throw new Error(t('Upload a PNG, JPEG or WebP image up to 2 MB'))
      }
      const body = new FormData()
      body.append('file', file)
      const response = await api.post<{
        success: boolean
        message: string
        data: { url: string }
      }>('/api/option/site-contact/image', body)
      return requireServerSuccess(response.data).data.url
    },
    onSuccess: (url, { id }) => {
      const index = form.getValues('items').findIndex((item) => item.id === id)
      if (index >= 0) {
        form.setValue(`items.${index}.imageUrl`, url, {
          shouldDirty: true,
          shouldValidate: true,
        })
      }
    },
    onError: (error) => handleServerError(error),
  })
  let saveLabel = t('Save support contacts')
  if (update.isPending) saveLabel = t('Saving...')
  if (upload.isPending) saveLabel = t('Uploading...')
  const busy = options.isPending || update.isPending || upload.isPending
  const save = async (values: SiteContactConfig) => {
    try {
      await update.mutateAsync({
        key: 'SiteContactConfig',
        value: JSON.stringify(values),
      })
      form.reset(values)
    } catch {
      form.setError('root', { message: t('Failed to update setting') })
    }
  }
  return (
    <SettingsSection title={t('Contact support')}>
      <p className='text-muted-foreground max-w-2xl text-sm leading-6'>
        {t(
          'Add your support contacts. Visitors can copy details or scan an uploaded image. Saving publishes these contacts to everyone.'
        )}
      </p>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(save)}>
          <SettingsSwitchField
            controlId='contact-enabled'
            label={t('Show contact support')}
            description={t(
              'The support button appears when enabled and at least one contact is saved.'
            )}
            checked={form.watch('enabled')}
            onCheckedChange={(value) =>
              form.setValue('enabled', value, { shouldDirty: true })
            }
            disabled={busy || options.isError}
          />
          <fieldset
            disabled={busy || options.isError}
            className='min-w-0 space-y-4'
          >
            <legend className='mb-3 text-sm font-semibold'>
              {t('Support contacts')}
            </legend>
            {fields.map((item, index) => {
              const type = form.watch(`items.${index}.type`)
              const imageUrl = form.watch(`items.${index}.imageUrl`)
              return (
                <div
                  key={item.fieldKey}
                  className='bg-muted/15 min-w-0 rounded-2xl border p-4 sm:p-5'
                >
                  <div className='mb-4 flex items-center justify-between'>
                    <span className='text-muted-foreground text-xs font-medium'>
                      {String(index + 1).padStart(2, '0')} /{' '}
                      {t(contactTypeLabels[type])}
                    </span>
                    <Button
                      type='button'
                      variant='ghost'
                      size='icon'
                      aria-label={t('Remove contact')}
                      onClick={() => remove(index)}
                    >
                      <Trash2 className='size-4' />
                    </Button>
                  </div>
                  <div className='grid gap-4 sm:grid-cols-2'>
                    <div className='space-y-2'>
                      <Label htmlFor={`contact-type-${item.id}`}>
                        {t('Contact method')}
                      </Label>
                      <Select
                        value={type}
                        onValueChange={(value) => {
                          if (value) {
                            form.setValue(
                              `items.${index}.type`,
                              value as typeof type,
                              { shouldDirty: true }
                            )
                          }
                        }}
                      >
                        <SelectTrigger
                          id={`contact-type-${item.id}`}
                          className='w-full'
                        >
                          <SelectValue>
                            {t(contactTypeLabels[type])}
                          </SelectValue>
                        </SelectTrigger>
                        <SelectContent>
                          {contactTypes.map((value) => (
                            <SelectItem key={value} value={value}>
                              {t(contactTypeLabels[value])}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </div>
                    <div className='space-y-2'>
                      <Label htmlFor={`contact-label-${item.id}`}>
                        {t('Contact label')}
                      </Label>
                      <Input
                        id={`contact-label-${item.id}`}
                        maxLength={40}
                        placeholder={t('For example: Customer care')}
                        {...form.register(`items.${index}.label`)}
                      />
                    </div>
                    <div className='space-y-2 sm:col-span-2'>
                      <Label htmlFor={`contact-value-${item.id}`}>
                        {t('Contact value')}
                      </Label>
                      <Input
                        id={`contact-value-${item.id}`}
                        maxLength={200}
                        placeholder={t(
                          'WeChat ID, email address or phone number'
                        )}
                        {...form.register(`items.${index}.value`)}
                      />
                    </div>
                    <div className='space-y-3 sm:col-span-2'>
                      <Label htmlFor={`contact-image-${item.id}`}>
                        <Upload className='mr-1 inline size-4' />
                        {t('Upload contact image')}
                      </Label>
                      <Input
                        id={`contact-image-${item.id}`}
                        type='file'
                        accept='image/png,image/jpeg,image/webp'
                        onChange={(event) => {
                          const file = event.target.files?.[0]
                          if (file) upload.mutate({ file, id: item.id })
                          event.target.value = ''
                        }}
                      />
                      <p className='text-muted-foreground text-xs'>
                        {t(
                          'PNG, JPEG or WebP. Up to 2 MB, 4096 × 4096 pixels.'
                        )}
                      </p>
                      {imageUrl && (
                        <div className='flex items-end gap-3'>
                          <img
                            src={imageUrl}
                            alt={t('Contact QR code')}
                            width='120'
                            height='120'
                            className='size-30 rounded-lg border bg-white object-contain p-2'
                          />
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            onClick={() =>
                              form.setValue(`items.${index}.imageUrl`, '', {
                                shouldDirty: true,
                              })
                            }
                          >
                            {t('Remove image')}
                          </Button>
                        </div>
                      )}
                    </div>
                  </div>
                  {form.formState.errors.items?.[index] && (
                    <p role='alert' className='text-destructive mt-3 text-sm'>
                      {t('Add a contact value or image')}
                    </p>
                  )}
                </div>
              )
            })}
            {!fields.length && (
              <p className='text-muted-foreground rounded-xl border border-dashed p-6 text-center text-sm'>
                {t('No contacts yet. Add your first contact below.')}
              </p>
            )}
            <Button
              type='button'
              variant='outline'
              disabled={fields.length >= 12}
              onClick={() =>
                append({
                  id: `contact-${Date.now()}-${Math.random().toString(36).slice(2, 9)}`,
                  type: 'wechat',
                  label: '',
                  value: '',
                  imageUrl: '',
                })
              }
            >
              <Plus />
              {t('Add contact')}
            </Button>
          </fieldset>
          {options.isError && (
            <div role='alert'>
              {t(
                'Site settings could not be loaded. Please retry before saving.'
              )}{' '}
              <Button
                type='button'
                variant='outline'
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
          <div className='flex justify-end border-t pt-4'>
            <Button type='submit' disabled={busy || options.isError}>
              {saveLabel}
            </Button>
          </div>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
