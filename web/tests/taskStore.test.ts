import { describe, it, expect } from 'vitest'
import { applyCreated, applyEvent, sortTasks, reconcile, applyInfo, parseFilename } from '../app/utils/taskStore'
import type { Task, TaskProgress } from '../app/types/task'

function task(id: number, updatedAt: string | null, extra: Partial<Task> = {}): Task {
  return { id, name: `任务${id}`, status: 'start', progress: null, updatedAt, ...extra }
}

describe('sortTasks', () => {
  it('finish 跳顶：updatedAt 倒序', () => {
    const tasks = new Map<number, Task>([
      [1, task(1, '2026-12-06 10:00:00')],
      [2, task(2, '2026-12-06 09:00:00')],
    ])
    // 任务2完成，时间戳更新
    applyEvent(tasks, { taskId: 2, taskName: '', status: 'finish', progress: { current: 10, total: 10 }, updatedAt: '2026-12-06 11:00:00' })
    expect(sortTasks(tasks.values()).map(t => t.id)).toEqual([2, 1])
  })

  it('progress 不重排：null 时间戳事件不改变顺序', () => {
    const tasks = new Map<number, Task>([
      [1, task(1, '2026-12-06 10:00:00')],
      [2, task(2, '2026-12-06 09:00:00')],
    ])
    const before = sortTasks(tasks.values()).map(t => t.id)
    applyEvent(tasks, { taskId: 2, taskName: '', status: 'start', progress: { current: 5, total: 10 }, updatedAt: null })
    expect(sortTasks(tasks.values()).map(t => t.id)).toEqual(before)
  })

  it('null 视为最旧', () => {
    const tasks = new Map<number, Task>([
      [1, task(1, null)],
      [2, task(2, '2026-12-06 09:00:00')],
    ])
    expect(sortTasks(tasks.values()).map(t => t.id)).toEqual([2, 1])
  })
})

describe('reconcile', () => {
  it('服务端较新者胜', () => {
    const tasks = new Map<number, Task>([[1, task(1, '2026-12-06 10:00:00', { status: 'start' })]])
    reconcile(tasks, [task(1, '2026-12-06 11:00:00', { status: 'finish' })])
    expect(tasks.get(1)!.status).toBe('finish')
    expect(tasks.get(1)!.updatedAt).toBe('2026-12-06 11:00:00')
  })

  it('本地较新保留本地（订阅后新事件）', () => {
    const tasks = new Map<number, Task>([[1, task(1, '2026-12-06 12:00:00', { status: 'finish' })]])
    reconcile(tasks, [task(1, '2026-12-06 10:00:00', { status: 'start' })])
    expect(tasks.get(1)!.status).toBe('finish')
  })

  it('服务端缺失的本地条目保留', () => {
    const tasks = new Map<number, Task>([[9, task(9, '2026-12-06 12:00:00')]])
    reconcile(tasks, [task(1, '2026-12-06 10:00:00')])
    expect(tasks.has(9)).toBe(true)
    expect(tasks.has(1)).toBe(true)
  })

  it('search 不带进度：合并保留本地已知进度', () => {
    const tasks = new Map<number, Task>([[1, task(1, '2026-12-06 10:00:00', { progress: { current: 40, total: 100 } })]])
    reconcile(tasks, [task(1, '2026-12-06 11:00:00', { progress: null })])
    expect(tasks.get(1)!.progress).toEqual({ current: 40, total: 100 })
  })
})

describe('applyCreated', () => {
  it('不存在时插入', () => {
    const tasks = new Map<number, Task>()
    applyCreated(tasks, task(9, '2026-12-06 14:00:00', { progress: { current: 0, total: 5 } }))
    expect(tasks.size).toBe(1)
    expect(tasks.get(9)!.progress).toEqual({ current: 0, total: 5 })
  })

  it('SSE 已先插入时幂等 patch：空名不覆盖、null 时间戳保留', () => {
    const tasks = new Map<number, Task>()
    applyEvent(tasks, { taskId: 9, taskName: '价格对比', status: 'start', progress: { current: 0, total: 5 }, updatedAt: '2026-12-06 14:00:00' })
    applyCreated(tasks, task(9, null, { name: '', progress: { current: 0, total: 5 } }))
    expect(tasks.size).toBe(1)
    expect(tasks.get(9)!.name).toBe('价格对比')
    expect(tasks.get(9)!.updatedAt).toBe('2026-12-06 14:00:00')
  })
})

describe('applyInfo', () => {
  it('patch 选中任务进度', () => {
    const tasks = new Map<number, Task>([[1, task(1, '2026-12-06 10:00:00', { progress: { current: 0, total: 100 } })]])
    applyInfo(tasks, 1, { current: 60, total: 100 })
    expect(tasks.get(1)!.progress).toEqual({ current: 60, total: 100 })
  })

  it('进度为 null 时保留本地', () => {
    const tasks = new Map<number, Task>([[1, task(1, '2026-12-06 10:00:00', { progress: { current: 60, total: 100 } })]])
    applyInfo(tasks, 1, null)
    expect(tasks.get(1)!.progress).toEqual({ current: 60, total: 100 })
  })

  it('current 缺失归一化为 0（防 NaN）', () => {
    const tasks = new Map<number, Task>([[1, task(1, '2026-12-06 10:00:00')]])
    // 模拟旧快照缺 current 字段的运行时形态
    applyInfo(tasks, 1, { total: 5000 } as TaskProgress)
    expect(tasks.get(1)!.progress).toEqual({ current: 0, total: 5000 })
  })
})

describe('parseFilename', () => {
  it('filename*=UTF-8 优先并解码', () => {
    expect(parseFilename(`attachment; filename="a.xlsx"; filename*=UTF-8''%E7%BB%93%E6%9E%9C.xlsx`, 'fb')).toBe('结果.xlsx')
  })
  it('回退 quoted filename', () => {
    expect(parseFilename('attachment; filename="result.xlsx"', 'fb')).toBe('result.xlsx')
  })
  it('无头回退 fallback', () => {
    expect(parseFilename(undefined, '任务名')).toBe('任务名')
  })
})
