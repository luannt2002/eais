import { expect, test } from '@playwright/test'

const protectedRoutes = ['/', '/query', '/ingest', '/evidence', '/operations', '/governance', '/access', '/analytics']

for (const route of protectedRoutes) {
  test(`anonymous ${route} is redirected to /login without leaking data`, async ({ page }) => {
    await page.goto(route)
    await expect(page).toHaveURL(/\/login/)
    await expect(page.getByRole('button', { name: /Đăng nhập bằng tài khoản công ty/ })).toBeVisible()
    await expect(page.locator('body')).not.toContainText('abc-infra')
  })
}
