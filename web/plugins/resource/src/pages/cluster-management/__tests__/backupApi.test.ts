/**
 * backupApi service adapter 单元测试（生产 read model + 写操作仍抛未开放）。
 */
import { describe, it, expect, vi, afterEach } from 'vitest'

const { getMock, postMock } = vi.hoisted(() => ({ getMock: vi.fn(), postMock: vi.fn() }))
vi.mock('../api/clusterApi', () => ({ getClusterApiClient: () => ({ get: getMock, post: postMock }) }))

const OLD_ENV = { ...import.meta.env }

afterEach(() => {
  vi.resetModules()
  getMock.mockReset()
  postMock.mockReset()
  Object.assign(import.meta.env, OLD_ENV)
})

describe('backupApi 生产路径（无 fixture 标志）', () => {
  it('四类列表读取后端 read model', async () => {
    getMock.mockResolvedValue({ items: [] })
    const mod = await import('../api/backupApi')
    expect(await mod.getBackupPolicies('cluster-a', { keyword: 'daily' })).toEqual([])
    expect(await mod.getBackupTasks('cluster-a')).toEqual([])
    expect(await mod.getRestoreTasks('cluster-a')).toEqual([])
    expect(await mod.getBackupRepositories('cluster-a')).toEqual([])
    expect(getMock).toHaveBeenNthCalledWith(1, '/api/v1/resources/clusters/cluster-a/backups/policies', { params: { keyword: 'daily' } })
  })

  it('备份计划读取 dry-run plan', async () => {
    postMock.mockResolvedValue({ status: 'ready', components: ['etcd'], steps: [], checks: [] })
    const mod = await import('../api/backupApi')
    const plan = await mod.planBackup('cluster-a', ['etcd'], 'primary')
    expect(plan.status).toBe('ready')
    expect(postMock).toHaveBeenCalledWith('/api/v1/resources/clusters/cluster-a/backups/plan', { components: ['etcd'], repository: 'primary' })
  })

  it('恢复计划读取 dry-run plan', async () => {
    postMock.mockResolvedValue({ status: 'ready', backupFile: 'backup-1', components: ['etcd'], steps: [], checks: [] })
    const mod = await import('../api/backupApi')
    const plan = await mod.planRestore('cluster-a', 'backup-1', ['etcd'], 'restore')
    expect(plan.status).toBe('ready')
    expect(postMock).toHaveBeenCalledWith('/api/v1/resources/clusters/cluster-a/backups/restore-plan', { backupFile: 'backup-1', components: ['etcd'], targetNamespace: 'restore' })
  })

  it('写操作抛未开放', async () => {
    const mod = await import('../api/backupApi')
    await expect(mod.createBackupPolicy('', {} as never)).rejects.toThrow(/Unavailable/)
    await expect(mod.deleteBackupPolicy('', 'x')).rejects.toThrow(/Unavailable/)
    await expect(mod.createRestoreTask('', {} as never)).rejects.toThrow(/Unavailable/)
    await expect(mod.createBackupRepository('', {} as never)).rejects.toThrow(/Unavailable/)
  })
})
