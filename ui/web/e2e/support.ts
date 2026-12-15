import { expect, type Page } from '@playwright/test'

export interface Watch {
  consoleErrors: string[]
  badResponses: string[]
}

export function watch(page: Page, tolerate: RegExp[] = []): Watch {
  const w: Watch = { consoleErrors: [], badResponses: [] }
  page.on('console', (m) => {
    if (m.type() === 'error' && !tolerate.some((r) => r.test(m.text()))) w.consoleErrors.push(m.text())
  })
  page.on('response', (r) => {
    if (r.status() >= 400 && !tolerate.some((t) => t.test(`${r.status()} ${r.url()}`))) {
      w.badResponses.push(`${r.status()} ${r.request().method()} ${r.url()}`)
    }
  })
  return w
}

export function expectClean(w: Watch) {
  expect(w.consoleErrors, 'console errors').toEqual([])
  expect(w.badResponses, 'HTTP 4xx/5xx').toEqual([])
}

export async function selectTenant(page: Page, tenant: string) {
  const sel = page.locator('aside select:visible').first()
  await expect(sel).toBeVisible()
  await sel.selectOption({ value: tenant })
  await expect(sel).toHaveValue(tenant)
}

export async function ask(page: Page, text: string) {
  const box = page.getByPlaceholder(/Ví dụ: Doanh thu/)
  await box.fill(text)
  await page.getByRole('button', { name: 'Gửi truy vấn' }).click()
}
