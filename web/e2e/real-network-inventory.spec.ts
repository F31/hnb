import { test, expect } from '@playwright/test'

const enabled = process.env.REAL_BACKEND === '1'
const clusterDisplayName = process.env.REAL_NETWORK_CLUSTER_NAME ?? 'host-cluster'

test.describe.configure({ retries: 0 })

test.describe('真实后端网络清单', () => {
  test.skip(!enabled, 'set REAL_BACKEND=1 and HNB_ADMIN_PASSWORD to run against a live control plane')

  test('lists Gateway API resources and network policies from the target', async ({ page }) => {
    test.setTimeout(180_000)
    const password = process.env.HNB_ADMIN_PASSWORD
    expect(password, 'HNB_ADMIN_PASSWORD is required').toBeTruthy()

    await page.goto('/login')
    await page.fill('#username', process.env.HNB_ADMIN_USERNAME ?? 'admin')
    await page.fill('#password', password!)
    await page.click('button[type="submit"]')
    await page.waitForURL((url) => !url.pathname.endsWith('/login'), { timeout: 60_000 })

    await page.goto('/resource/network')
    await expect(page.locator('.page-title')).toHaveText('网络', { timeout: 60_000 })
    await page.getByRole('button', { name: '网关与策略', exact: true }).click()

    await expect(page.locator('.gateway-policies')).toBeVisible({ timeout: 60_000 })
    await expect(page.locator('.inventory-toolbar select')).toHaveValue(/.+/, { timeout: 60_000 })
    await expect(page.locator('.inventory-toolbar select option:checked')).toHaveText(clusterDisplayName)

    await expect(page.locator('.inventory-block').nth(0)).toContainText('traefik', { timeout: 60_000 })
    await expect(page.locator('.inventory-block').nth(1)).toContainText('hnb-app/hnb-gateway')
    await expect(page.locator('.inventory-block').nth(2).locator('tbody tr')).toHaveCount(3)
    await expect(page.locator('.inventory-block').nth(2)).toContainText('hnb-app/demo-ready-public')
    await expect(page.locator('.inventory-block').nth(3)).toContainText('暂无数据')
    await expect(page.getByText('NO_NETWORK_POLICY', { exact: true })).toBeVisible()

    await page.getByRole('button', { name: '刷新', exact: true }).click()
    await expect(page.locator('.inventory-block').nth(1)).toContainText('hnb-app/hnb-gateway', { timeout: 60_000 })
  })
})
