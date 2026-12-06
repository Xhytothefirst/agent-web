import { describe, it, expect } from 'vitest'
import { applyEvent } from '../app/utils/taskStore'
import type { Task, SseTaskEvent } from '../app/types/task'

function seed(): Map<number, Task> {
  return new Map<number, Task>([
    [1, { id: 1, name: '价格对比', status: 'start', progress: { current: 0, total: 100 }, updatedAt: '2026-12-06 10:00:00' }],
  ])
}

describe('applyEvent', () => {
  it('新任务插入：未知 taskId 作为新条目', () => {
    const tasks = seed()
    const ev: SseTaskEvent = {
      taskId: 2, taskName: '新任务', status: 'start',
      progress: { current: 0, total: 50 }, updatedAt: '2026-12-06 11:00:00',
    }
    applyEvent(tasks, ev)
    expect(tasks.get(2)).toMatchObject({ id: 2, name: '新任务', status: 'start', updatedAt: '2026-12-06 11:00:00' })
  })

  it('空名不覆盖：finish 事件 taskName 为空时保留原名', () => {
    const tasks = seed()
    applyEvent(tasks, {
      taskId: 1, taskName: '', status: 'finish',
      progress: { current: 100, total: 100 }, updatedAt: '2026-12-06 12:00:00',
    })
    const t = tasks.get(1)!
    expect(t.name).toBe('价格对比')
    expect(t.status).toBe('finish')
    expect(t.updatedAt).toBe('2026-12-06 12:00:00')
  })

  it('进度事件空时间戳：updatedAt 为 null 时保留原时间戳，仅更新进度', () => {
    const tasks = seed()
    applyEvent(tasks, {
      taskId: 1, taskName: '', status: 'start',
      progress: { current: 40, total: 100 }, updatedAt: null,
    })
    const t = tasks.get(1)!
    expect(t.updatedAt).toBe('2026-12-06 10:00:00')
    expect(t.progress).toEqual({ current: 40, total: 100 })
  })

  it('非空名覆盖：start 事件带名称时更新', () => {
    const tasks = seed()
    applyEvent(tasks, {
      taskId: 1, taskName: '改名', status: 'start',
      progress: { current: 0, total: 100 }, updatedAt: '2026-12-06 13:00:00',
    })
    expect(tasks.get(1)!.name).toBe('改名')
  })
})
