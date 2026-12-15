import { expect, test } from '@playwright/test'
import { ask, expectClean, selectTenant, watch } from './support'

test('abc-infra answers from SQL truth and switching tenant wipes chat state', async ({ page }) => {
  const w = watch(page)
  await page.goto('/query')
  await selectTenant(page, 'abc-infra')
  await ask(page, 'Máy xúc EX-03 ngày 15/09/2026 xuất bao nhiêu lít nhiên liệu?')
  await expect(page.locator('main')).toContainText('3.500')
  await expect(page.locator('main')).toContainText('SQL_QUERY')
  await selectTenant(page, 'acme-retail-e2e')
  await expect(page.locator('main')).not.toContainText('3.500')
  await expect(page.locator('main')).not.toContainText('EX-03')
  expectClean(w)
})
