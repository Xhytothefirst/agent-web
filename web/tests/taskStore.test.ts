import { describe, it, expect } from 'vitest'
import { applyInfo, parseFilename } from '../app/utils/taskStore'
import type { Task, TaskProgress } from '../app/types/task'

function task(id: number, extra: Partial<Task> = {}): Task {
  return {
    id,
    name: `任务${id}`,
    status: 'start',
    progress: null,
    createdAt: '2026-12-06 10:00:00',
    updatedAt: null,
    ...extra,
  }
}

describe('applyInfo', () => {
  it('同时回填状态与进度', () => {
    const tasks = new Map<number, Task>([[1, task(1, { progress: { current: 0, total: 100 } })]])
    applyInfo(tasks, 1, { status: 'finish', progress: { current: 60, total: 100 } })
    expect(tasks.get(1)!.status).toBe('finish')
    expect(tasks.get(1)!.progress).toEqual({ current: 60, total: 100 })
  })

  it('进度为 null 时保留本地已知值', () => {
    const tasks = new Map<number, Task>([[1, task(1, { progress: { current: 60, total: 100 } })]])
    applyInfo(tasks, 1, { status: 'finish', progress: null })
    expect(tasks.get(1)!.status).toBe('finish')
    expect(tasks.get(1)!.progress).toEqual({ current: 60, total: 100 })
  })

  it('current 缺失归一化为 0（防 NaN）', () => {
    const tasks = new Map<number, Task>([[1, task(1)]])
    // 模拟旧快照缺 current 字段的运行时形态
    applyInfo(tasks, 1, { status: 'start', progress: { total: 5000 } as TaskProgress })
    expect(tasks.get(1)!.progress).toEqual({ current: 0, total: 5000 })
  })

  it('任务不在缓存时不做任何事', () => {
    const tasks = new Map<number, Task>()
    applyInfo(tasks, 9, { status: 'finish', progress: { current: 1, total: 1 } })
    expect(tasks.size).toBe(0)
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
