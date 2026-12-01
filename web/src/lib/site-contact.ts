import { z } from 'zod'

export const contactTypes = ['wechat', 'email', 'phone', 'other'] as const
export const contactTypeLabels = {
  wechat: 'WeChat',
  email: 'Email',
  phone: 'Phone',
  other: 'Other',
} as const
export const siteContactSchema = z.object({
  enabled: z.boolean(),
  items: z
    .array(
      z
        .object({
          id: z.string().regex(/^[a-zA-Z0-9_-]{1,64}$/),
          type: z.enum(contactTypes),
          label: z.string().trim().max(40),
          value: z.string().trim().max(200),
          imageUrl: z
            .string()
            .max(200)
            .refine(
              (value) =>
                !value ||
                /^\/api\/site-contact\/image\/[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}\.(png|jpg|webp)$/.test(
                  value
                )
            ),
        })
        .refine((item) => Boolean(item.value || item.imageUrl), {
          message: 'Add a contact value or image',
        })
    )
    .max(12),
})
export type SiteContactConfig = z.infer<typeof siteContactSchema>
export const emptySiteContact: SiteContactConfig = { enabled: false, items: [] }
export function parseSiteContact(value: unknown): SiteContactConfig {
  try {
    const result = siteContactSchema.safeParse(
      typeof value === 'string' ? JSON.parse(value) : value
    )
    return result.success ? result.data : emptySiteContact
  } catch {
    return emptySiteContact
  }
}
