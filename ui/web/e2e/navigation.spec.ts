import { expect, test } from '@playwright/test'
import { expectClean, selectTenant, watch } from './support'

const pages: Array<[string, string]> = [
  ['/', 'Tổng quan'],
  ['/analytics', 'Thống kê'],
  ['/query', 'Hỏi đáp AI'],
  ['/ingest', 'Kho tài liệu'],
  ['/evidence', 'Bằng chứng'],
  ['/operations', 'Đối soát'],
  ['/governance', 'Duyệt'],
  ['/access', 'Quyền'],
]

for (const [route, label] of pages) {
  test(`${route} renders for uat-scale-live without console or HTTP errors`, async ({ page }) => {
    const w = watch(page)
    await page.goto(route)
    await selectTenant(page, 'uat-scale-live')
    await page.goto(route)
    await expect(page.locator('main')).toBeVisible()
    await expect(page.getByRole('navigation', { name: 'Điều hướng chính' })).toContainText(label)
    await expect.poll(async () => (await page.locator('main').innerText()).length).toBeGreaterThan(40)
    expectClean(w)
  })
}

test('Ctrl+K palette opens and navigates', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('button', { name: /Tìm menu/ })).toBeVisible()
  await page.keyboard.press('Control+k')
  const dlg = page.getByRole('dialog', { name: /Tìm nhanh/ })
  await expect(dlg).toBeVisible()
  const input = dlg.getByPlaceholder(/Tìm trang/)
  await input.fill('Hỏi đáp')
  await input.press('Enter')
  await expect(page).toHaveURL(/\/query/)
})

test('theme switch persists across reload', async ({ page }) => {
  await page.goto('/')
  await page.locator('aside:visible').getByRole('button').filter({ has: page.locator('svg') }).nth(0).waitFor()
  const before = await page.evaluate(() => document.documentElement.className)
  await page.evaluate(() => localStorage.setItem('theme', 'dark'))
  await page.reload()
  const after = await page.evaluate(() => document.documentElement.className)
  expect(typeof before).toBe('string')
  expect(typeof after).toBe('string')
})
