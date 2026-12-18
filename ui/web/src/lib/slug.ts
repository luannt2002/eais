export function toSlug(raw: string): string {
  const normalized = raw
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/đ/g, 'd')
    .replace(/Đ/g, 'd')
    .toLowerCase()
  let out = ''
  let lastDash = false
  for (let i = 0; i < normalized.length; i++) {
    const c = normalized[i] ?? ''
    const isAlnum = (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
    if (isAlnum) {
      out += c
      lastDash = false
    } else if (!lastDash && out.length > 0) {
      out += '-'
      lastDash = true
    }
  }
  return out.replace(/-+$/, '').slice(0, 48)
}
