import { test, expect } from '@playwright/test'

const enabled = process.env.REAL_BACKEND === '1'
const clusterId = process.env.REAL_GATEWAY_CLUSTER_ID ?? '00000000-0000-4000-8000-00000000000a'

test.describe.configure({ retries: 0 })

async function openGatewayTab(page: import('@playwright/test').Page) {
  await page.goto('/resource/network')
  await page.getByRole('button', { name: '网关与策略', exact: true }).click()
  await page.locator('.inventory-toolbar select').selectOption(clusterId)
  await page.waitForTimeout(12_000)
  await page.getByRole('button', { name: '刷新', exact: true }).click()
}

async function approveOperation(page: import('@playwright/test').Page) {
  await expect(page).toHaveURL(/\/resource\/operations\/[0-9a-f-]+$/, { timeout: 60_000 })
  await expect(page.locator('.summary-card .status-badge')).toHaveAttribute('data-status', 'pending_approval', { timeout: 60_000 })
  await page.getByRole('button', { name: '批准', exact: true }).click()
  await expect(page.locator('.summary-card .status-badge')).toHaveAttribute('data-status', 'succeeded', { timeout: 120_000 })
}

test.describe('真实后端 Gateway/HTTPRoute Portal 生命周期', () => {
  test.skip(!enabled, 'set REAL_BACKEND=1 and HNB_ADMIN_PASSWORD to run against a live control plane')

  test('creates, updates, rolls back and deletes Gateway/HTTPRoute', async ({ page }) => {
    test.setTimeout(360_000)
    const password = process.env.HNB_ADMIN_PASSWORD
    expect(password, 'HNB_ADMIN_PASSWORD is required').toBeTruthy()
    const suffix = Date.now().toString().slice(-8)
    const gatewayName = `hnb-ui-gw-${suffix}`
    const routeName = `hnb-ui-route-${suffix}`

    await page.goto('/login')
    await page.fill('#username', process.env.HNB_ADMIN_USERNAME ?? 'admin')
    await page.fill('#password', password!)
    await page.click('button[type="submit"]')
    await page.waitForURL((url) => !url.pathname.endsWith('/login'), { timeout: 60_000 })

    await openGatewayTab(page)

    await page.getByRole('button', { name: '新建/更新 Gateway', exact: true }).click()
    const gatewayForm = page.locator('.intent-form')
    await gatewayForm.locator('input').nth(0).fill(gatewayName)
    await gatewayForm.locator('input').nth(1).fill('default')
    await gatewayForm.locator('select').nth(0).selectOption({ index: 0 })
    await gatewayForm.locator('input').nth(2).fill('80')
    await gatewayForm.getByRole('button', { name: '提交审批', exact: true }).click()
    await approveOperation(page)

    await openGatewayTab(page)
    const row = page.locator('table tbody tr').filter({ hasText: `default/${gatewayName}` }).first()
    await expect(row).toBeVisible({ timeout: 60_000 })

    await page.getByRole('button', { name: '新建/更新 Gateway', exact: true }).click()
    const updateForm = page.locator('.intent-form')
    await updateForm.locator('input').nth(0).fill(gatewayName)
    await updateForm.locator('input').nth(1).fill('default')
    await updateForm.locator('select').nth(0).selectOption({ index: 0 })
    await updateForm.locator('input').nth(2).fill('8080')
    await updateForm.getByRole('button', { name: '提交审批', exact: true }).click()
    await approveOperation(page)

    await openGatewayTab(page)
    const updatedRow = page.locator('table tbody tr').filter({ hasText: `default/${gatewayName}` }).first()
    await expect(updatedRow.getByRole('button', { name: '回滚', exact: true })).toBeVisible({ timeout: 60_000 })
    page.once('dialog', (dialog) => dialog.accept())
    await updatedRow.getByRole('button', { name: '回滚', exact: true }).click()
    await approveOperation(page)

    await openGatewayTab(page)
    const restoredRow = page.locator('table tbody tr').filter({ hasText: `default/${gatewayName}` }).first()
    await expect(restoredRow.getByRole('button', { name: '回滚', exact: true })).toHaveCount(0, { timeout: 60_000 })

    await page.getByRole('button', { name: '新建/更新 HTTPRoute', exact: true }).click()
    const routeForm = page.locator('.intent-form')
    await routeForm.locator('input').nth(0).fill(routeName)
    await routeForm.locator('input').nth(1).fill('default')
    await routeForm.locator('select').nth(0).selectOption({ index: 0 })
    await routeForm.locator('input').nth(3).fill('hnb.example.com')
    await routeForm.locator('input').nth(4).fill('kubernetes')
    await routeForm.locator('input').nth(5).fill('443')
    await routeForm.getByRole('button', { name: '提交审批', exact: true }).click()
    await approveOperation(page)

    await openGatewayTab(page)
    const routeRow = page.locator('table tbody tr').filter({ hasText: `default/${routeName}` }).first()
    await expect(routeRow).toBeVisible({ timeout: 60_000 })

    page.once('dialog', (dialog) => dialog.accept())
    await routeRow.getByRole('button', { name: '删除', exact: true }).click()
    await approveOperation(page)
    await openGatewayTab(page)
    await expect(page.locator('table tbody tr').filter({ hasText: `default/${routeName}` })).toHaveCount(0, { timeout: 60_000 })

    page.once('dialog', (dialog) => dialog.accept())
    await page.locator('table tbody tr').filter({ hasText: `default/${gatewayName}` }).getByRole('button', { name: '删除', exact: true }).click()
    await approveOperation(page)
    await openGatewayTab(page)
    await expect(page.locator('table tbody tr').filter({ hasText: `default/${gatewayName}` })).toHaveCount(0, { timeout: 60_000 })
  })
})
