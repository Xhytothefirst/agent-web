import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { nextTick } from 'vue'
import { AxiosError } from 'axios'
import type { AxiosResponse } from 'axios'
import type { Task } from '../app/types/task'

// mock axios 实例（保留真实的 serverErrorMessage 等工具函数）
const { getMock, postMock } = vi.hoisted(() => ({ getMock: vi.fn(), postMock: vi.fn() }))
vi.mock('../app/utils/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../app/utils/api')>()),
  api: { get: getMock, post: postMock },
}))

// 受控 EventSource：记录实例，手动触发 open/message/error
class FakeEventSource {
  static instances: FakeEventSource[] = []
  url: string
  readyState = 0
  onopen: (() => void) | null = null
  onerror: ((e: unknown) => void) | null = null
  private listeners: Record<string, Array<(e: { data: string }) => void>> = {}
  constructor(url: string) {
    this.url = url
    FakeEventSource.instances.push(this)
  }
  addEventListener(type: string, cb: (e: { data: string }) => void) {
    (this.listeners[type] ??= []).push(cb)
  }
  removeEventListener() {}
  close() { this.readyState = 2 }
  emitOpen() { this.readyState = 1; this.onopen?.() }
  emitError() { this.readyState = 2; this.onerror?.(new Error('disconnect')) }
  emit(name: string, data: unknown) {
    for (const cb of this.listeners[name] ?? []) cb({ data: JSON.stringify(data) })
  }
}
vi.stubGlobal('EventSource', FakeEventSource)

import { useTaskBoard } from '../app/composables/useTaskBoard'

function task(id: number, updatedAt: string, extra: Partial<Task> = {}): Task {
  return { id, name: `任务${id}`, status: 'start', progress: null, updatedAt, ...extra }
}
const ok = <T>(data: T) => ({ data: { code: 200, data, message: 'ok' } })

/** 构造后端 FailApiResp 风格的 500 错误；blob=true 模拟下载场景的 Blob 错误体 */
function err500(message: string | null, blob = false): AxiosError {
  const body = { code: 500, ...(message != null ? { message } : {}) }
  const data = blob ? new Blob([JSON.stringify(body)], { type: 'application/json' }) : body
  return new AxiosError('Request failed with status code 500', 'ERR_BAD_RESPONSE', undefined, undefined,
    { status: 500, data } as unknown as AxiosResponse)
}

async function settle() {
  for (let i = 0; i < 4; i++) { await nextTick(); await Promise.resolve() }
}

beforeEach(() => {
  FakeEventSource.instances = []
  getMock.mockReset()
  postMock.mockReset()
})
afterEach(() => { vi.clearAllMocks() })

describe('useTaskBoard', () => {
  it('订阅 /task/sse 的 task 事件；挂载即拉 search 并默认选中首条', async () => {
    getMock.mockResolvedValue(ok([task(1, '2026-12-06 10:00:00'), task(2, '2026-12-06 11:00:00')]))
    const board = useTaskBoard()
    expect(FakeEventSource.instances).toHaveLength(1)
    expect(FakeEventSource.instances[0]!.url).toBe('/task/sse')

    // 挂载即加载，不依赖 SSE OPEN
    await settle()
    expect(getMock).toHaveBeenCalledWith('/task/search')
    expect(board.sorted.value.map(t => t.id)).toEqual([2, 1])
    expect(board.selectedId.value).toBe(2) // 默认选中排序后第一个
  })

  it('SSE 增量更新列表与排序', async () => {
    getMock.mockResolvedValue(ok([task(1, '2026-12-06 10:00:00')]))
    const board = useTaskBoard()
    const es = FakeEventSource.instances[0]!
    es.emitOpen()
    await settle()

    es.emit('task', { taskId: 2, taskName: '新任务', status: 'start', progress: { current: 0, total: 10 }, updatedAt: '2026-12-06 12:00:00' })
    await settle()
    expect(board.sorted.value.map(t => t.id)).toEqual([2, 1])
    expect(board.selectedId.value).toBe(1) // 新任务不抢选中
  })

  it('重连（CLOSED→OPEN）重拉 search 对账', async () => {
    const searchCalls = () => getMock.mock.calls.filter(c => c[0] === '/task/search').length
    getMock.mockResolvedValue(ok([task(1, '2026-12-06 10:00:00')]))
    const board = useTaskBoard()
    const es = FakeEventSource.instances[0]!
    es.emitOpen()
    await settle()
    expect(searchCalls()).toBe(1)

    getMock.mockResolvedValue(ok([task(1, '2026-12-06 10:00:00'), task(3, '2026-12-06 13:00:00')]))
    es.emitError()
    await settle()
    es.emitOpen()
    await settle()
    expect(searchCalls()).toBe(2)
    expect(board.tasks.has(3)).toBe(true)
  })

  it('选中切换拉 info 渲染进度；失败保留本地', async () => {
    getMock.mockResolvedValue(ok([task(1, '2026-12-06 10:00:00', { progress: { current: 10, total: 100 } }), task(2, '2026-12-06 11:00:00')]))
    const board = useTaskBoard()
    FakeEventSource.instances[0]!.emitOpen()
    await settle()
    // 默认选中 2，触发 info
    expect(getMock).toHaveBeenCalledWith('/task/info/2')

    getMock.mockResolvedValueOnce(ok({ ...task(1, '2026-12-06 10:00:00'), progress: { current: 55, total: 100 } }))
    board.select(1)
    await settle()
    expect(getMock).toHaveBeenCalledWith('/task/info/1')
    expect(board.tasks.get(1)!.progress).toEqual({ current: 55, total: 100 })

    // info 失败保留本地进度
    getMock.mockRejectedValueOnce(new Error('500'))
    board.select(2)
    await settle()
    expect(board.tasks.get(1)!.progress).toEqual({ current: 55, total: 100 })
  })
})

describe('createTask', () => {
  const created = (id: number, extra: Partial<Task> = {}): Task =>
    task(id, '2026-12-06 14:00:00', { name: '价格对比', progress: { current: 0, total: 5 }, ...extra })

  it('成功入列并自动选中（含空列表），触发 info，单独放宽超时', async () => {
    getMock.mockResolvedValue(ok([]))
    postMock.mockResolvedValue(ok(created(99)))
    const board = useTaskBoard()
    await settle()
    expect(board.selectedId.value).toBeNull()

    await board.createTask(new File(['x'], 'a.xlsx'))
    await settle()

    expect(postMock).toHaveBeenCalledWith('/task/start', expect.any(FormData), { timeout: 120_000 })
    expect(board.tasks.has(99)).toBe(true)
    expect(board.selectedId.value).toBe(99)
    expect(board.uploading.value).toBe(false)
    expect(board.createError.value).toBeNull()
    expect(getMock).toHaveBeenCalledWith('/task/info/99')
  })

  it('失败展示通用提示，选中与列表不变', async () => {
    getMock.mockResolvedValue(ok([task(1, '2026-12-06 10:00:00')]))
    const board = useTaskBoard()
    await settle()
    expect(board.selectedId.value).toBe(1)

    postMock.mockRejectedValue(new Error('500'))
    await board.createTask(new File(['x'], 'a.xlsx'))
    await settle()

    expect(board.createError.value).toBe('创建失败')
    expect(board.selectedId.value).toBe(1)
    expect(board.tasks.size).toBe(1)
    expect(board.uploading.value).toBe(false)
  })

  it('SSE 先于响应到达：幂等收敛不重复插入，创建成功后才选中', async () => {
    getMock.mockResolvedValue(ok([]))
    let resolvePost!: (v: unknown) => void
    postMock.mockReturnValue(new Promise(r => { resolvePost = r }))
    const board = useTaskBoard()
    const es = FakeEventSource.instances[0]!
    await settle()

    const pending = board.createTask(new File(['x'], 'a.xlsx'))
    expect(board.uploading.value).toBe(true)
    es.emit('task', { taskId: 99, taskName: '价格对比', status: 'start', progress: { current: 0, total: 5 }, updatedAt: '2026-12-06 14:00:00' })
    await settle()
    expect(board.tasks.size).toBe(1)
    expect(board.selectedId.value).toBeNull() // 尚未创建成功，不选中

    resolvePost(ok(created(99)))
    await pending
    await settle()
    expect(board.tasks.size).toBe(1)
    expect(board.selectedId.value).toBe(99)
    expect(board.tasks.get(99)!.progress).toEqual({ current: 0, total: 5 })
  })

  it('上传期间外来 start 事件不抢选中；创建成功后切换', async () => {
    getMock.mockResolvedValue(ok([task(1, '2026-12-06 10:00:00')]))
    let resolvePost!: (v: unknown) => void
    postMock.mockReturnValue(new Promise(r => { resolvePost = r }))
    const board = useTaskBoard()
    const es = FakeEventSource.instances[0]!
    await settle()
    expect(board.selectedId.value).toBe(1)

    const pending = board.createTask(new File(['x'], 'a.xlsx'))
    es.emit('task', { taskId: 100, taskName: '外来任务', status: 'start', progress: { current: 0, total: 3 }, updatedAt: '2026-12-06 15:00:00' })
    await settle()
    expect(board.selectedId.value).toBe(1)

    resolvePost(ok(created(99)))
    await pending
    await settle()
    expect(board.selectedId.value).toBe(99)
  })
})

describe('500 错误展示（serverError 触发右侧通知）', () => {
  it('createTask 500：展示后端 message，左侧无通用提示，选中与列表不变', async () => {
    getMock.mockResolvedValue(ok([task(1, '2026-12-06 10:00:00')]))
    const board = useTaskBoard()
    await settle()

    postMock.mockRejectedValue(err500('无空闲得物设备'))
    await board.createTask(new File(['x'], 'a.xlsx'))
    await settle()

    expect(board.serverError.value).toEqual({ message: '无空闲得物设备' })
    expect(board.createError.value).toBeNull()
    expect(board.selectedId.value).toBe(1)
    expect(board.tasks.size).toBe(1)
    expect(board.uploading.value).toBe(false)
  })

  it('createTask 500 无 message：回退通用提示', async () => {
    getMock.mockResolvedValue(ok([]))
    const board = useTaskBoard()
    await settle()

    postMock.mockRejectedValue(err500(null))
    await board.createTask(new File(['x'], 'a.xlsx'))
    expect(board.serverError.value).toEqual({ message: '服务器错误（500）' })
    expect(board.createError.value).toBeNull()
  })

  it('createTask 非 500 失败：保留左侧通用提示，serverError 为空', async () => {
    getMock.mockResolvedValue(ok([]))
    const board = useTaskBoard()
    await settle()

    postMock.mockRejectedValue(new Error('Network Error'))
    await board.createTask(new File(['x'], 'a.xlsx'))
    expect(board.createError.value).toBe('创建失败')
    expect(board.serverError.value).toBeNull()
  })

  it('search 500：展示后端 message，不中断渲染', async () => {
    getMock.mockRejectedValue(err500('数据库错误'))
    const board = useTaskBoard()
    await settle()
    expect(board.serverError.value).toEqual({ message: '数据库错误' })
    expect(board.sorted.value).toEqual([])
  })

  it('info 500：展示后端 message 且保留本地进度', async () => {
    getMock.mockResolvedValue(ok([task(1, '2026-12-06 10:00:00', { progress: { current: 10, total: 100 } }), task(2, '2026-12-06 11:00:00')]))
    const board = useTaskBoard()
    await settle() // 默认选中 2，info 成功

    getMock.mockRejectedValueOnce(err500('进度快照缺失'))
    board.select(1)
    await settle()
    expect(board.serverError.value).toEqual({ message: '进度快照缺失' })
    expect(board.tasks.get(1)!.progress).toEqual({ current: 10, total: 100 })
  })

  it('切换选中清除旧 500 提示；创建成功也清除', async () => {
    getMock.mockResolvedValue(ok([task(1, '2026-12-06 10:00:00'), task(2, '2026-12-06 11:00:00')]))
    const board = useTaskBoard()
    await settle()

    postMock.mockRejectedValueOnce(err500('无空闲得物设备'))
    await board.createTask(new File(['x'], 'a.xlsx'))
    expect(board.serverError.value).toEqual({ message: '无空闲得物设备' })

    board.select(1)
    expect(board.serverError.value).toBeNull()
    await settle()
    expect(board.serverError.value).toBeNull() // info 成功，保持空

    postMock.mockRejectedValueOnce(err500('设备发现失败'))
    await board.createTask(new File(['x'], 'a.xlsx'))
    expect(board.serverError.value).toEqual({ message: '设备发现失败' })

    postMock.mockResolvedValueOnce(ok(task(99, '2026-12-06 14:00:00')))
    await board.createTask(new File(['x'], 'a.xlsx'))
    expect(board.serverError.value).toBeNull()
  })

  it('下载 500：解析 Blob 错误体 message，走右侧通知而非按钮下方提示', async () => {
    getMock.mockResolvedValue(ok([task(1, '2026-12-06 10:00:00', { status: 'finish' })]))
    const board = useTaskBoard()
    await settle()

    getMock.mockRejectedValueOnce(err500('缺少结果', true))
    await board.downloadResult(board.tasks.get(1)!)
    expect(board.serverError.value).toEqual({ message: '缺少结果' })
    expect(board.downloadError.value).toBeNull()
    expect(board.downloading.value).toBe(false)
  })

  it('下载非 500 失败：保留按钮下方通用提示', async () => {
    getMock.mockResolvedValue(ok([task(1, '2026-12-06 10:00:00', { status: 'finish' })]))
    const board = useTaskBoard()
    await settle()

    getMock.mockRejectedValueOnce(new Error('Network Error'))
    await board.downloadResult(board.tasks.get(1)!)
    expect(board.downloadError.value).toBe('下载失败')
    expect(board.serverError.value).toBeNull()
  })

  it('相同 message 连续 500：每次都是新对象，可重复触发通知', async () => {
    getMock.mockResolvedValue(ok([]))
    const board = useTaskBoard()
    await settle()

    postMock.mockRejectedValue(err500('无空闲得物设备'))
    await board.createTask(new File(['x'], 'a.xlsx'))
    const first = board.serverError.value
    await board.createTask(new File(['x'], 'a.xlsx'))
    const second = board.serverError.value
    expect(first).toEqual({ message: '无空闲得物设备' })
    expect(second).toEqual(first)
    expect(second).not.toBe(first) // 新引用 → watch 再次触发
  })
})
