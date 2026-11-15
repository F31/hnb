import { test, expect } from '@playwright/test'

const enabled = process.env.REAL_BACKEND === '1'

test.describe.configure({ retries: 0 })

test.describe('真实后端节点审批', () => {
  test.skip(!enabled, 'set REAL_BACKEND=1, HNB_ADMIN_PASSWORD and REAL_OPERATION_ID to run against a live control plane')

  test('approves a pending node-drain Operation from OperationDetail', async ({ page }) => {
    test.setTimeout(180_000)
    const operationId = process.env.REAL_OPERATION_ID
    const password = process.env.HNB_ADMIN_PASSWORD
    expect(operationId, 'REAL_OPERATION_ID is required').toBeTruthy()
    expect(password, 'HNB_ADMIN_PASSWORD is required').toBeTruthy()

    await page.goto('/login')
    await page.fill('#username', process.env.HNB_ADMIN_USERNAME ?? 'admin')
    await page.fill('#password', password!)
    await page.click('button[type="submit"]')

    await page.waitForURL((url) => !url.pathname.endsWith('/login'), { timeout: 60_000 })
    await page.waitForTimeout(3_000)

    await page.goto(`/resource/operations/${operationId}`)
    await expect(page.locator('.operation-id')).toHaveText(operationId!, { timeout: 30_000 })

    const approve = page.getByRole('button', { name: '批准', exact: true })
    await expect(approve).toBeVisible({ timeout: 30_000 })
    await approve.click()

    const apiBase = process.env.REAL_API_BASE ?? 'http://127.0.0.1:8001'
    let terminal = ''
    for (let i = 0; i < 60; i++) {
      const token = await page.evaluate(() => localStorage.getItem('hnb_token'))
      const res = await page.request.get(`${apiBase}/api/v1/operations/${operationId}`, {
        headers: { Authorization: `Bearer ${token}` },
      })
      expect(res.ok()).toBeTruthy()
      const body = await res.json()
      if (['succeeded', 'failed', 'cancelled'].includes(body.data.status)) {
        terminal = body.data.status
        break
      }
      await page.waitForTimeout(2_000)
    }
    expect(terminal, 'operation did not reach a terminal state').not.toBe('')

    await page.reload()
    await expect(page.locator('.operation-id')).toHaveText(operationId!, { timeout: 30_000 })
    await expect(page.locator('.summary-row').first().locator('.status-badge')).toHaveText('成功', { timeout: 30_000 })
    await expect(approve).toHaveCount(0)
  })
})
