import { describe, it, expect } from 'vitest'
import { applyEvent } from '../app/utils/taskStore'
import type { Task, SseTaskEvent } from '../app/types/task'

function seed(): Map<number, Task> {
  return new Map<number, Task>([
    [1, { id: 1, name: '价格对比', status: 'start', progress: { current: 0, total: 100 }, createdAt: '2026-12-06 10:00:00', updatedAt: null }],
  ])
}

function ev(partial: Partial<SseTaskEvent> & { taskId: number }): SseTaskEvent {
  return {
    event: 'progress',
    taskName: '',
    status: 'start',
    progress: { current: 0, total: 100 },
    updatedAt: null,
    ...partial,
  }
}

describe('applyEvent', () => {
  it('未知 taskId 不插入：页外事件被丢弃', () => {
    const tasks = seed()
    applyEvent(tasks, ev({ taskId: 2, taskName: '新任务', event: 'create' }))
    expect(tasks.has(2)).toBe(false)
    expect(tasks.size).toBe(1)
  })

  it('页内任务只 patch 字段，不改变 Map 顺序', () => {
    const tasks = seed()
    tasks.set(2, { id: 2, name: '任务2', status: 'start', progress: null, createdAt: '2026-12-06 09:00:00', updatedAt: null })
    const before = [...tasks.keys()]
    applyEvent(tasks, ev({ taskId: 1, status: 'finish', progress: { current: 100, total: 100 } }))
    expect([...tasks.keys()]).toEqual(before)
    expect(tasks.get(1)!.status).toBe('finish')
    expect(tasks.get(1)!.progress).toEqual({ current: 100, total: 100 })
  })

  it('空 taskName 不清空名称，非空名称才覆盖', () => {
    const tasks = seed()
    applyEvent(tasks, ev({ taskId: 1, taskName: '' }))
    expect(tasks.get(1)!.name).toBe('价格对比')
    applyEvent(tasks, ev({ taskId: 1, taskName: '改名' }))
    expect(tasks.get(1)!.name).toBe('改名')
  })

  it('忽略事件中的 updatedAt', () => {
    const tasks = seed()
    applyEvent(tasks, ev({ taskId: 1, updatedAt: '2026-12-06 12:00:00' }))
    expect(tasks.get(1)!.updatedAt).toBeNull()
  })
})
