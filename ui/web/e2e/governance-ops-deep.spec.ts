import { expect, test } from '@playwright/test'
import { expectClean, selectTenant, watch } from './support'

test('governance config: presets, secret leak 422, diff, discard & audit chain', async ({ page }) => {
  const w = watch(page, [/422.*\/v1\/config\/draft/, /422 \(Unprocessable Entity\)/])
  await page.goto('/governance?tab=config')
  await selectTenant(page, 'acme-retail-e2e')

  await page.getByRole('button', { name: /CSKH Thương mại/ }).click()
  const promptBox = page.locator('textarea').first()
  await expect(promptBox).toBeVisible()
  const original = await promptBox.inputValue()

  await promptBox.fill('secret sk-proj-1234567890abcdef1234567890')
  await page.getByRole('button', { name: /Lưu nháp/ }).click()
  await expect(page.locator('main')).toContainText(/SECRET|bí mật|422/i)

  await promptBox.fill((original || 'Trợ lý ACME Retail E2E chỉ dựa trên tài liệu chính thức.') + ' ')
  await page.getByRole('button', { name: /Lưu nháp/ }).click()
  const compareBtn = page.getByRole('button', { name: /So sánh \(/ })
  await expect(compareBtn).toBeVisible()
  await compareBtn.click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.keyboard.press('Escape')

  await page.getByRole('button', { name: /Hủy nháp/ }).click()

  await page.getByRole('button', { name: 'Chuỗi kiểm toán' }).click()
  await expect(page.locator('main')).toContainText('VALID CHAIN')
  expectClean(w)
})

test('operations deep: SQLGuard, MCP, Red-Team 6/6, McNemar & Baseline Compare', async ({ page }) => {
  const w = watch(page, [/422.*\/v1\/tools\/sql\/validate/, /422 \(Unprocessable Entity\)/])
  await page.goto('/operations')
  await selectTenant(page, 'acme-retail-e2e')

  await page.getByRole('button', { name: /Kho Kết nối/ }).click()
  const sqlInput = page.getByPlaceholder(/truy vấn SQL|câu lệnh SQL|SELECT/i).first()
  await sqlInput.fill('DROP TABLE users;')
  await page.getByRole('button', { name: /Kiểm định SQL/i }).click()
  await expect(page.locator('main')).toContainText(/422|BỊ CHẶN|only SELECT/i)

  await page.getByRole('button', { name: /tools\/list/i }).click()
  await expect(page.locator('main')).toContainText('eais_calculate_table')

  await page.getByRole('button', { name: /Cổng phát hành/ }).click()
  await page.getByRole('button', { name: /Chạy Red-Team/i }).click()
  await expect(page.locator('main')).toContainText(/6\s*\/\s*6/)

  await page.getByRole('button', { name: /Tính p-value/i }).click()
  await expect(page.locator('main')).toContainText('SIGNIFICANT')

  await page.getByRole('button', { name: /So sánh ngay/i }).click()
  await expect(page.locator('main')).toContainText('OUT_OF_SCOPE')
  expectClean(w)
})

test('ingest inspect drawer and evidence tabs render cleanly', async ({ page }) => {
  const w = watch(page)
  await page.goto('/ingest')
  await selectTenant(page, 'uat-scale-live')
  await page.getByRole('button', { name: /Soi kiểm định/ }).first().click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.keyboard.press('Escape')

  await page.goto('/evidence')
  await page.getByRole('button', { name: /Giám sát Chặn/ }).click()
  await expect(page.locator('main')).toBeVisible()
  expectClean(w)
})
