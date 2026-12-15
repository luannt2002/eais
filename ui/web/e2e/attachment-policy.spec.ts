import { expect, test } from '@playwright/test'
import { attachmentPolicy, isAttachmentAllowed } from '../src/components/query/attachmentPolicy'

const textOnly = {
  input: { text: true, image: false, file: false, audio: false },
  output: { text: true, image: false, file: false, video: false },
}

test.describe('attachmentPolicy', () => {
  test('hides attachments for text-only and unknown capabilities', () => {
    expect(attachmentPolicy(textOnly).enabled).toBe(false)
    expect(attachmentPolicy(undefined).enabled).toBe(false)
    expect(attachmentPolicy(textOnly).summary).toEqual(['Văn bản'])
  })

  test('accepts only enabled kinds', () => {
    const p = attachmentPolicy({ ...textOnly, input: { ...textOnly.input, image: true } })
    expect(p.enabled).toBe(true)
    expect(p.accept).toBe('image/*')
    expect(isAttachmentAllowed(p, 'image/png')).toBe(true)
    expect(isAttachmentAllowed(p, 'text/plain')).toBe(false)
  })

  test('offers both kinds when image and file are on', () => {
    const p = attachmentPolicy({ ...textOnly, input: { ...textOnly.input, image: true, file: true } })
    expect(p.buttonLabel).toBe('Đính kèm ảnh / tệp')
    expect(p.accept).toContain('.pdf')
  })
})
