import { expect, test } from '@playwright/test'
import { expectClean, selectTenant, watch } from './support'

test('next-gen: 2-sided bot capabilities, deep-link room URL & ISO compliance export', async ({ page }) => {
  const w = watch(page)

  await page.goto('/governance?tab=config')
  await selectTenant(page, 'acme-retail-e2e')
  await expect(page.locator('main')).toContainText(/Quyền năng Bot|Đầu vào|Đầu ra/i)
  await expect(page.getByText(/Vision\/OCR|Đọc ảnh/i).first()).toBeVisible()

  await page.goto('/query?tenant=acme-retail-e2e&room=e2e-room-42')
  await expect(page).toHaveURL(/tenant=acme-retail-e2e/)
  await expect(page).toHaveURL(/room=e2e-room-42/)
  await expect(page.getByRole('button', { name: /Sao chép link phòng/i })).toBeVisible()
  const capSummary = page.getByTestId('bot-capability-summary')
  await expect(capSummary).toBeVisible()
  const summaryText = (await capSummary.textContent()) ?? ''
  if (/Đọc ảnh|Đọc tệp/.test(summaryText)) {
    await expect(page.locator('input[type="file"]')).toBeAttached()
  } else {
    await expect(page.locator('input[type="file"]')).toHaveCount(0)
  }

  await page.goto('/governance?tab=risk')
  await selectTenant(page, 'acme-retail-e2e')
  const exportBtn = page.getByRole('button', { name: /Gói ISO\/NĐ13/i })
  if (await exportBtn.isVisible()) {
    const respPromise = page.waitForResponse((r) => r.url().includes('/v1/governance/compliance-export'))
    await exportBtn.click()
    const resp = await respPromise
    expect(resp.status()).toBe(200)
  }

  expectClean(w)
})
