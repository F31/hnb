import { test, expect } from '@playwright/test'

const enabled = process.env.REAL_BACKEND === '1'
const clusterId = process.env.REAL_NODE_CLUSTER_ID ?? '00000000-0000-4000-8000-00000000000a'
const nodeId = process.env.REAL_NODE_ID ?? '10-60-131-187'
const apiBase = process.env.REAL_API_BASE ?? 'http://127.0.0.1:8001'

type Pod = { metadata?: { name?: string }; status?: { phase?: string } }

test.describe.configure({ retries: 0 })

test.describe('真实后端节点容器组', () => {
  test.skip(!enabled, 'set REAL_BACKEND=1 and HNB_ADMIN_PASSWORD to run against a live control plane')

  test('lists, searches, paginates and opens pod YAML', async ({ page }) => {
    test.setTimeout(180_000)
    const password = process.env.HNB_ADMIN_PASSWORD
    expect(password, 'HNB_ADMIN_PASSWORD is required').toBeTruthy()

    await page.goto('/login')
    await page.fill('#username', process.env.HNB_ADMIN_USERNAME ?? 'admin')
    await page.fill('#password', password!)
    await page.click('button[type="submit"]')
    await page.waitForURL((url) => !url.pathname.endsWith('/login'), { timeout: 60_000 })

    const token = await page.evaluate(() => localStorage.getItem('hnb_token'))
    const api = await page.request.get(
      `${apiBase}/api/v1/proxy/${encodeURIComponent(clusterId)}/api/v1/pods?fieldSelector=${encodeURIComponent(`spec.nodeName=${nodeId}`)}&limit=500`,
      { headers: { Authorization: `Bearer ${token}` } },
    )
    expect(api.ok()).toBeTruthy()
    const allPods: Pod[] = (await api.json()).items ?? []
    expect(allPods.length).toBeGreaterThan(10)
    const firstName = allPods[0].metadata?.name
    expect(firstName).toBeTruthy()

    await page.goto(`/resource/clusters/${clusterId}/nodes/${nodeId}/pods`)
    await expect(page.locator('.node-pods')).toBeVisible({ timeout: 60_000 })
    await expect(page.locator('.node-tab.active')).toHaveText('容器组')
    await expect(page.locator('.hnb-pagination__status')).toHaveText(
      new RegExp(`Page 1 of \\d+, ${allPods.length} items`),
      { timeout: 60_000 },
    )
    await expect(page.locator('.hnb-table tbody tr')).toHaveCount(10)

    const search = page.locator('.pod-toolbar input')
    await search.fill(firstName!)
    await page.getByRole('button', { name: '查询', exact: true }).click()
    await expect(page.locator('.hnb-table tbody tr').first()).toContainText(firstName!, { timeout: 60_000 })

    await search.fill('')
    await page.getByRole('button', { name: '查询', exact: true }).click()
    await expect(page.locator('.hnb-pagination__status')).toHaveText(
      new RegExp(`Page 1 of \\d+, ${allPods.length} items`),
      { timeout: 60_000 },
    )
    await page.getByRole('button', { name: 'Next page' }).click()
    await expect(page.locator('.hnb-pagination__status')).toHaveText(
      new RegExp(`Page 2 of \\d+, ${allPods.length} items`),
      { timeout: 60_000 },
    )

    await page.getByRole('button', { name: '查看 YAML', exact: true }).first().click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toBeVisible()
    await expect(dialog).toContainText('容器组 YAML')
    await expect(dialog.locator('.yaml-view')).toContainText('"metadata"')
    await expect(dialog.locator('.yaml-view')).toContainText('"name"')
  })
})
