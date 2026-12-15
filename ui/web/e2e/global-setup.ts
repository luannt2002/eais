import { chromium, type FullConfig } from '@playwright/test'
import { mkdirSync } from 'node:fs'

export default async function globalSetup(config: FullConfig) {
  const user = process.env.SSO_SEED_ADMIN_USER
  const password = process.env.SSO_SEED_ADMIN_PASSWORD
  if (!user || !password) {
    throw new Error('Thiếu SSO_SEED_ADMIN_USER / SSO_SEED_ADMIN_PASSWORD: chạy qua `set -a && source ../../.env.live && set +a`')
  }
  const baseURL = config.projects[0]?.use.baseURL ?? 'http://localhost:5173'
  const launch = config.projects[0]?.use.launchOptions
  const browser = await chromium.launch(launch)
  const page = await browser.newPage({ baseURL })
  await page.goto('/login')
  await page.getByRole('button', { name: /Đăng nhập bằng tài khoản công ty/ }).click()
  await page.locator('#username').fill(user)
  await page.locator('#password').fill(password)
  await page.getByRole('button', { name: 'Đăng nhập', exact: true }).click()
  await page.waitForURL((u) => u.origin === new URL(baseURL).origin && !/\/(login|auth)/.test(u.pathname))
  mkdirSync('e2e/.auth', { recursive: true })
  await page.context().storageState({ path: 'e2e/.auth/state.json' })
  await browser.close()
}
