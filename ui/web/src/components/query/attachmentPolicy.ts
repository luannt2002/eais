import type { BotCapabilities, OutputKind } from '../../api/types'

const FILE_EXTENSIONS = ['.pdf', '.docx', '.xlsx', '.pptx', '.txt', '.md', '.csv', '.json'] as const

export interface AttachmentPolicy {
  image: boolean
  file: boolean
  enabled: boolean
  accept: string
  buttonLabel: string
  outputKinds: OutputKind[]
  summary: string[]
}

export function attachmentPolicy(caps: BotCapabilities | undefined): AttachmentPolicy {
  const image = caps?.input.image === true
  const file = caps?.input.file === true
  const accept = [...(image ? ['image/*'] : []), ...(file ? FILE_EXTENSIONS : [])].join(',')
  const buttonLabel = image && file ? 'Đính kèm ảnh / tệp' : image ? 'Đính kèm ảnh' : 'Đính kèm tệp'
  const outputKinds: OutputKind[] = [
    ...(caps?.output.image ? (['image'] as const) : []),
    ...(caps?.output.file ? (['file'] as const) : []),
    ...(caps?.output.video ? (['video'] as const) : []),
  ]
  const summary = [
    'Văn bản',
    ...(image ? ['Đọc ảnh'] : []),
    ...(file ? ['Đọc tệp'] : []),
    ...(caps?.input.audio ? ['Âm thanh'] : []),
    ...(caps?.output.image ? ['Tạo ảnh'] : []),
    ...(caps?.output.file ? ['Tạo tệp'] : []),
    ...(caps?.output.video ? ['Tạo video'] : []),
  ]
  return { image, file, enabled: image || file, accept, buttonLabel, outputKinds, summary }
}

export function isAttachmentAllowed(policy: AttachmentPolicy, mimeType: string): boolean {
  return mimeType.startsWith('image/') ? policy.image : policy.file
}
