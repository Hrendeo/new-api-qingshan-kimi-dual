import { describe, expect, it } from 'vitest'

import { parseSiteContact, siteContactSchema } from '../site-contact'

describe('published support contacts', () => {
  it('accepts image-only WeChat contacts and text contacts', () => {
    const config = {
      enabled: true,
      items: [
        {
          id: 'wechat',
          type: 'wechat',
          label: '客服',
          value: '',
          imageUrl:
            '/api/site-contact/image/12345678-1234-1234-1234-123456789abc.png',
        },
        {
          id: 'phone',
          type: 'phone',
          label: '电话',
          value: '12345',
          imageUrl: '',
        },
      ],
    }
    expect(parseSiteContact(JSON.stringify(config))).toEqual(config)
  })
  it('rejects executable and outside image URLs and empty contacts', () => {
    for (const imageUrl of [
      'javascript:alert(1)',
      'https://other.test/image.png',
      '/api/site-contact/image/../../app.env',
      '',
    ]) {
      expect(
        siteContactSchema.safeParse({
          enabled: true,
          items: [{ id: 'x', type: 'wechat', label: '', value: '', imageUrl }],
        }).success
      ).toBe(false)
    }
    expect(parseSiteContact('broken')).toEqual({ enabled: false, items: [] })
  })
})
