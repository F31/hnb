import { test, expect } from '@playwright/test'

const enabled = process.env.REAL_BACKEND === '1'
const clusterId = process.env.REAL_STORAGE_CLUSTER_ID ?? '00000000-0000-4000-8000-00000000000a'
const namespace = process.env.REAL_STORAGE_NAMESPACE ?? 'default'
const sourcePVC = process.env.REAL_STORAGE_PVC ?? ''
const storageClass = process.env.REAL_STORAGE_CLASS ?? 'hnb-topolvm'
const snapshotClass = process.env.REAL_SNAPSHOT_CLASS ?? ''
const expandSize = process.env.REAL_STORAGE_EXPAND_SIZE ?? '2Gi'

test.describe.configure({ retries: 0 })

async function approvals(page: import('@playwright/test').Page) {
  await expect(page).toHaveURL(/\/resource\/operations\/[0-9a-f-]+$/, { timeout: 60_000 })
  await expect(page.locator('.summary-card .status-badge')).toHaveAttribute('data-status', 'pending_approval', { timeout: 60_000 })
  await page.getByRole('button', { name: '批准', exact: true }).click()
  await expect(page.locator('.summary-card .status-badge')).toHaveAttribute('data-status', 'succeeded', { timeout: 120_000 })
}

async function openPVCs(page: import('@playwright/test').Page) {
  await page.goto(`/container/storage?cluster=${encodeURIComponent(clusterId)}&namespace=${encodeURIComponent(namespace)}`)
  await page.getByRole('tab', { name: '存储卷声明', exact: true }).click()
  await page.waitForTimeout(12_000)
  await page.getByRole('button', { name: '刷新', exact: true }).click()
  return page.locator('tbody tr').filter({ hasText: sourcePVC }).first()
}

async function openSnapshotTab(page: import('@playwright/test').Page) {
  await page.goto(`/container/storage?cluster=${encodeURIComponent(clusterId)}&namespace=${encodeURIComponent(namespace)}`)
  await page.getByRole('tab', { name: '快照', exact: true }).click()
  await page.waitForTimeout(12_000)
  await page.getByRole('button', { name: '刷新', exact: true }).click()
}

test.describe('真实存储生命周期演练', () => {
  test.skip(!enabled || !sourcePVC || !snapshotClass, 'set REAL_BACKEND=1, REAL_STORAGE_PVC, REAL_SNAPSHOT_CLASS and a disposable source PVC')

  test('expands, snapshots, restores, clones and reclaims', async ({ page }) => {
    test.setTimeout(480_000)
    const password = process.env.HNB_ADMIN_PASSWORD
    expect(password, 'HNB_ADMIN_PASSWORD is required').toBeTruthy()
    const suffix = Date.now().toString().slice(-8)
    const snapshotName = `hnb-drill-snap-${suffix}`
    const restoredName = `hnb-drill-restored-${suffix}`
    const cloneName = `hnb-drill-clone-${suffix}`

    await page.goto('/login')
    await page.fill('#username', process.env.HNB_ADMIN_USERNAME ?? 'admin')
    await page.fill('#password', password!)
    await page.click('button[type="submit"]')
    await page.waitForURL((url) => !url.pathname.endsWith('/login'), { timeout: 60_000 })

    let sourceRow = await openPVCs(page)
    await expect(sourceRow).toBeVisible({ timeout: 60_000 })
    await sourceRow.getByRole('button', { name: '更多', exact: true }).click()
    await sourceRow.getByRole('button', { name: '扩容', exact: true }).click()
    const expandDrawer = page.locator('.hnb-drawer').filter({ hasText: '扩容存储卷声明' })
    await expandDrawer.locator('input').first().fill(expandSize.replace(/[A-Za-z]+$/, ''))
    await expandDrawer.getByRole('button', { name: '确定', exact: true }).click()
    await approvals(page)

    sourceRow = await openPVCs(page)
    await expect(sourceRow).toContainText(expandSize, { timeout: 60_000 })
    await sourceRow.getByRole('button', { name: '更多', exact: true }).click()
    await sourceRow.getByRole('button', { name: '创建快照', exact: true }).click()
    const snapshotDrawer = page.locator('.hnb-drawer').filter({ hasText: '创建存储快照' })
    await snapshotDrawer.locator('input').first().fill(snapshotName)
    await snapshotDrawer.getByRole('button', { name: '确定', exact: true }).click()
    await approvals(page)

    await openSnapshotTab(page)
    await expect(page.locator('tbody tr').filter({ hasText: snapshotName })).toBeVisible({ timeout: 60_000 })
    await page.locator('tbody tr').filter({ hasText: snapshotName }).getByRole('button', { name: '恢复', exact: true }).click()
    const restoreDrawer = page.locator('.hnb-drawer').filter({ hasText: '从快照恢复 PVC' })
    await restoreDrawer.locator('input').first().fill(restoredName)
    await restoreDrawer.locator('select').selectOption(storageClass)
    await restoreDrawer.getByRole('button', { name: '确定', exact: true }).click()
    await approvals(page)

    await openPVCs(page)
    await expect(page.locator('tbody tr').filter({ hasText: restoredName })).toBeVisible({ timeout: 60_000 })
    sourceRow = page.locator('tbody tr').filter({ hasText: sourcePVC }).first()
    await sourceRow.getByRole('button', { name: '更多', exact: true }).click()
    await sourceRow.getByRole('button', { name: '克隆', exact: true }).click()
    const cloneDrawer = page.locator('.hnb-drawer').filter({ hasText: '克隆 PVC' })
    await cloneDrawer.locator('input').first().fill(cloneName)
    await cloneDrawer.locator('select').selectOption(storageClass)
    await cloneDrawer.getByRole('button', { name: '确定', exact: true }).click()
    await approvals(page)

    await openPVCs(page)
    for (const name of [restoredName, cloneName]) {
      await page.locator('tbody tr').filter({ hasText: name }).getByRole('button', { name: '删除', exact: true }).click()
      const deleteDrawer = page.locator('.hnb-drawer').filter({ hasText: '删除 PVC / 保留卷' })
      await deleteDrawer.locator('select').selectOption('retain')
      await deleteDrawer.getByRole('button', { name: '确定', exact: true }).click()
      await approvals(page)
      await openPVCs(page)
      await expect(page.locator('tbody tr').filter({ hasText: name })).toHaveCount(0, { timeout: 60_000 })
    }

    await openSnapshotTab(page)
    page.once('dialog', (dialog) => dialog.accept())
    await page.locator('tbody tr').filter({ hasText: snapshotName }).getByRole('button', { name: '删除快照', exact: true }).click()
    await approvals(page)
    await openSnapshotTab(page)
    await expect(page.locator('tbody tr').filter({ hasText: snapshotName })).toHaveCount(0, { timeout: 60_000 })
  })
})
