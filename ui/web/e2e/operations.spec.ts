import { expect, test } from '@playwright/test'
import { expectClean, selectTenant, watch } from './support'

test('exact reconcile opens a ticket and closing it resolves', async ({ page }) => {
  const w = watch(page)
  await page.goto('/operations')
  await selectTenant(page, 'acme-retail-e2e')
  await page.getByRole('button', { name: 'Đối soát ngay' }).click()
  await expect(page.locator('main')).toContainText('HELD')
  await page.getByRole('button', { name: 'Đóng phiếu' }).first().click()
  await expect(page.locator('main')).toContainText('RESOLVED')
  expectClean(w)
})
