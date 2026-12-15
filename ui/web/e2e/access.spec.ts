import { expect, test } from '@playwright/test'
import { expectClean, selectTenant, watch } from './support'

test('force logout and keyvault rotation give visible feedback', async ({ page }) => {
  const w = watch(page)
  await page.goto('/access')
  await selectTenant(page, 'acme-retail-e2e')
  await page.getByRole('button', { name: 'Thu hồi phiên' }).click()
  await expect(page.getByText(/Middleware 401: BẬT/)).toBeVisible()
  await page.getByRole('button', { name: /Kiểm định xoay khóa/ }).click()
  await expect(page.getByText(/Xoay vòng v1 → v2 thành công/)).toBeVisible()
  expectClean(w)
})
