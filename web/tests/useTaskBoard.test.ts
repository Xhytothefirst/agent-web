import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { nextTick } from 'vue'
import { AxiosError } from 'axios'
import type { AxiosResponse } from 'axios'
import type { PageResult, Task } from '../app/types/task'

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

function task(id: number, createdAt = '2026-12-06 10:00:00', extra: Partial<Task> = {}): Task {
  return { id, name: `任务${id}`, status: 'start', progress: null, createdAt, updatedAt: null, ...extra }
}
function pageOf(list: Task[], page = 1, total = list.length, pageSize = 10): PageResult<Task> {
  return { page, pageSize, total, list }
}
const ok = <T>(data: T) => ({ data: { code: 200, data, message: 'ok' } })

/** 构造后端 FailApiResp 风格的 500 错误；blob=true 模拟下载场景的 Blob 错误体 */
function err500(message: string | null, blob = false): AxiosError {
  const body = { code: 500, ...(message != null ? { message } : {}) }
  const data = blob ? new Blob([JSON.stringify(body)], { type: 'application/json' }) : body
  return new AxiosError('Request failed with status code 500', 'ERR_BAD_RESPONSE', undefined, undefined,
    { status: 500, data } as unknown as AxiosResponse)
}

function deferred<T>() {
  let resolve!: (v: T) => void
  const promise = new Promise<T>((r) => { resolve = r })
  return { promise, resolve }
}

interface ApiMock {
  search?: (params: { page: number; pageSize: number }) => PageResult<Task> | Promise<PageResult<Task>>
  info?: (id: number) => Task | Promise<Task>
}

/** 按 URL 分派 GET：/task/search 取分页，/task/info/:id 取详情 */
function mockApi(opts: ApiMock) {
  getMock.mockImplementation((url: string, config?: { params?: { page?: number; pageSize?: number } }) => {
    if (url === '/task/search') {
      const params = { page: config?.params?.page ?? 1, pageSize: config?.params?.pageSize ?? 10 }
      return Promise.resolve(opts.search?.(params) ?? pageOf([])).then(ok)
    }
    const m = /^\/task\/info\/(\d+)$/.exec(url)
    if (m) {
      const id = Number(m[1])
      return Promise.resolve(opts.info?.(id) ?? task(id)).then(ok)
    }
    return Promise.resolve(ok(null))
  })
}

const searchCalls = () => getMock.mock.calls.filter((c) => c[0] === '/task/search')
const infoCalls = () => getMock.mock.calls.filter((c) => String(c[0]).startsWith('/task/info/'))
const searchParams = () => searchCalls().map((c) => (c[1] as { params: { page: number; pageSize: number } }).params)

async function settle() {
  for (let i = 0; i < 6; i++) { await nextTick(); await Promise.resolve() }
}

beforeEach(() => {
  FakeEventSource.instances = []
  getMock.mockReset()
  postMock.mockReset()
})
afterEach(() => {
  vi.clearAllMocks()
  vi.useRealTimers()
})

describe('初始加载与分页', () => {
  it('按页请求、服务端顺序渲染、默认选中首条并拉 info', async () => {
    mockApi({ search: () => pageOf([task(3), task(1)], 1, 12) })
    const board = useTaskBoard()
    await settle()

    expect(searchParams()).toEqual([{ page: 1, pageSize: 10 }])
    expect(board.tasks.value.map((t) => t.id)).toEqual([3, 1])
    expect(board.page.value).toBe(1)
    expect(board.total.value).toBe(12)
    expect(board.selectedId.value).toBe(3)
    expect(getMock).toHaveBeenCalledWith('/task/info/3')
  })

  it('翻页整页替换并选中新页首条', async () => {
    mockApi({
      search: ({ page }) => (page === 2 ? pageOf([task(5), task(4)], 2, 12) : pageOf([task(3), task(1)], 1, 12)),
    })
    const board = useTaskBoard()
    await settle()

    board.goToPage(2)
    await settle()

    expect(searchParams()).toEqual([{ page: 1, pageSize: 10 }, { page: 2, pageSize: 10 }])
    expect(board.tasks.value.map((t) => t.id)).toEqual([5, 4])
    expect(board.selectedId.value).toBe(5)
    expect(board.page.value).toBe(2)
  })

  it('过期响应被丢弃：第 1 页晚到不覆盖第 2 页', async () => {
    const first = deferred<PageResult<Task>>()
    let calls = 0
    mockApi({
      search: () => {
        calls++
        if (calls === 1) return first.promise
        return pageOf([task(9), task(8)], 2, 12)
      },
    })
    const board = useTaskBoard()
    board.goToPage(2)
    await settle()
    expect(board.page.value).toBe(2)
    expect(board.tasks.value.map((t) => t.id)).toEqual([9, 8])

    first.resolve(pageOf([task(1), task(2)], 1, 12))
    await settle()
    expect(board.page.value).toBe(2)
    expect(board.tasks.value.map((t) => t.id)).toEqual([9, 8])
  })

  it('页码越界收敛到最后一页', async () => {
    mockApi({
      search: ({ page }) => {
        if (page === 5) return pageOf([], 5, 12)
        if (page === 2) return pageOf([task(7), task(6)], 2, 12)
        return pageOf([task(9)], 1, 12)
      },
    })
    const board = useTaskBoard()
    await settle()

    board.goToPage(5)
    await settle()

    expect(searchParams().map((p) => p.page)).toEqual([1, 5, 2])
    expect(board.page.value).toBe(2)
    expect(board.tasks.value.map((t) => t.id)).toEqual([7, 6])
    expect(board.selectedId.value).toBe(7)
  })

  it('总条数为 0：清空选中并显示空列表', async () => {
    mockApi({ search: () => pageOf([], 1, 0) })
    const board = useTaskBoard()
    await settle()
    expect(board.total.value).toBe(0)
    expect(board.tasks.value).toEqual([])
    expect(board.selectedId.value).toBeNull()
  })
})

describe('SSE', () => {
  async function mountWithSelection() {
    mockApi({ search: () => pageOf([task(3), task(1)], 1, 12) })
    const board = useTaskBoard()
    const es = FakeEventSource.instances[0]!
    await settle()
    return { board, es }
  }

  it('页内未选中任务完成：状态翻转、顺序不变', async () => {
    const { board, es } = await mountWithSelection()
    es.emit('task', {
      event: 'progress', taskId: 1, taskName: '', status: 'finish',
      progress: { current: 10, total: 10 }, updatedAt: '2026-12-06 12:00:00',
    })
    await settle()
    expect(board.tasks.value.map((t) => t.id)).toEqual([3, 1])
    expect(board.tasks.value[1]!.status).toBe('finish')
    expect(board.tasks.value[1]!.progress).toEqual({ current: 10, total: 10 })
  })

  it('页外任务事件被忽略：列表与 total 不变', async () => {
    const { board, es } = await mountWithSelection()
    es.emit('task', {
      event: 'progress', taskId: 99, taskName: '', status: 'finish',
      progress: { current: 1, total: 1 }, updatedAt: '2026-12-06 12:00:00',
    })
    await settle()
    expect(board.tasks.value.map((t) => t.id)).toEqual([3, 1])
    expect(board.total.value).toBe(12)
  })

  it('未知 event 类型被丢弃', async () => {
    const { board, es } = await mountWithSelection()
    es.emit('task', {
      event: 'weird', taskId: 1, taskName: '', status: 'finish',
      progress: { current: 1, total: 1 }, updatedAt: null,
    })
    await settle()
    expect(board.tasks.value[1]!.status).toBe('start')
  })

  it('create 事件 debounce 后刷新当前页并保持选中', async () => {
    vi.useFakeTimers()
    mockApi({ search: () => pageOf([task(3), task(1)], 1, 12) })
    const board = useTaskBoard()
    await vi.advanceTimersByTimeAsync(0)
    await settle()
    const es = FakeEventSource.instances[0]!
    expect(searchCalls()).toHaveLength(1)

    es.emit('task', {
      event: 'create', taskId: 77, taskName: '价格对比', status: 'start',
      progress: { current: 0, total: 5 }, updatedAt: '2026-12-06 14:00:00',
    })
    expect(searchCalls()).toHaveLength(1)
    await vi.advanceTimersByTimeAsync(250)
    await settle()

    expect(searchCalls()).toHaveLength(2)
    expect(searchParams()[1]).toEqual({ page: 1, pageSize: 10 })
    expect(board.selectedId.value).toBe(3)
    vi.useRealTimers()
  })

  it('上传中 create 事件不刷新；创建成功跳第 1 页并选中新任务', async () => {
    vi.useFakeTimers()
    let created = false
    mockApi({
      search: () => (created ? pageOf([task(99, '2026-12-06 14:00:00'), task(1), task(3)], 1, 13) : pageOf([task(3), task(1)], 1, 12)),
    })
    const pendingPost = deferred<unknown>()
    postMock.mockReturnValue(pendingPost.promise)
    const board = useTaskBoard()
    await vi.advanceTimersByTimeAsync(0)
    await settle()
    const es = FakeEventSource.instances[0]!
    expect(searchCalls()).toHaveLength(1)

    const creating = board.createTask(new File(['x'], 'a.xlsx'))
    expect(board.uploading.value).toBe(true)

    es.emit('task', { event: 'create', taskId: 99, taskName: '价格对比', status: 'start', progress: { current: 0, total: 5 }, updatedAt: '2026-12-06 14:00:00' })
    await vi.advanceTimersByTimeAsync(250)
    expect(searchCalls()).toHaveLength(1) // 跳过了 SSE 刷新

    created = true
    pendingPost.resolve(ok(task(99)))
    await creating
    await settle()

    expect(postMock).toHaveBeenCalledWith('/task/start', expect.any(FormData), { timeout: 120_000 })
    expect(searchParams()[1]).toEqual({ page: 1, pageSize: 10 })
    expect(board.selectedId.value).toBe(99)
    expect(board.tasks.value[0]!.id).toBe(99)
    expect(board.uploading.value).toBe(false)
    vi.useRealTimers()
  })
})

describe('重连', () => {
  it('重取当前页并对选中任务补 info，选中不变', async () => {
    let finished = false
    mockApi({
      search: () => pageOf([task(1, undefined, { status: finished ? 'finish' : 'start' })], 1, 1),
      info: (id) => task(id, undefined, { status: finished ? 'finish' : 'start', progress: finished ? { current: 5, total: 5 } : null }),
    })
    const board = useTaskBoard()
    const es = FakeEventSource.instances[0]!
    es.emitOpen()
    await settle()
    expect(searchCalls()).toHaveLength(1)
    expect(infoCalls()).toHaveLength(1)

    finished = true
    es.emitError()
    await settle()
    es.emitOpen()
    await settle()

    expect(searchCalls()).toHaveLength(2)
    expect(infoCalls()).toHaveLength(2)
    expect(board.selectedId.value).toBe(1)
    expect(board.selected.value?.status).toBe('finish')
    expect(board.selected.value?.progress).toEqual({ current: 5, total: 5 })
  })
})

describe('错误处理', () => {
  it('search 500：展示后端 message，列表为空', async () => {
    getMock.mockRejectedValue(err500('数据库错误'))
    const board = useTaskBoard()
    await settle()
    expect(board.serverError.value).toEqual({ message: '数据库错误' })
    expect(board.tasks.value).toEqual([])
  })

  it('info 500：展示后端 message 且保留本地状态与进度', async () => {
    mockApi({
      search: () => pageOf([task(1, undefined, { progress: { current: 10, total: 100 } }), task(2)], 1, 2),
      info: () => Promise.reject(err500('进度快照缺失')),
    })
    const board = useTaskBoard()
    await settle()
    expect(board.serverError.value).toEqual({ message: '进度快照缺失' })
    expect(board.tasks.value[0]!.progress).toEqual({ current: 10, total: 100 })
    expect(board.tasks.value[0]!.status).toBe('start')
  })

  it('create 500：右侧通知，左侧无通用提示，选中与列表不变', async () => {
    mockApi({ search: () => pageOf([task(1)], 1, 1) })
    const board = useTaskBoard()
    await settle()

    postMock.mockRejectedValue(err500('无空闲得物设备'))
    await board.createTask(new File(['x'], 'a.xlsx'))
    await settle()

    expect(board.serverError.value).toEqual({ message: '无空闲得物设备' })
    expect(board.createError.value).toBeNull()
    expect(board.selectedId.value).toBe(1)
    expect(board.tasks.value.map((t) => t.id)).toEqual([1])
    expect(board.uploading.value).toBe(false)
  })

  it('create 非 500 失败：左侧通用提示', async () => {
    mockApi({ search: () => pageOf([]) })
    const board = useTaskBoard()
    await settle()

    postMock.mockRejectedValue(new Error('Network Error'))
    await board.createTask(new File(['x'], 'a.xlsx'))
    expect(board.createError.value).toBe('创建失败')
    expect(board.serverError.value).toBeNull()
  })

  it('相同 message 连续 500：每次都是新对象，可重复触发通知', async () => {
    mockApi({ search: () => pageOf([]) })
    const board = useTaskBoard()
    await settle()

    postMock.mockRejectedValue(err500('无空闲得物设备'))
    await board.createTask(new File(['x'], 'a.xlsx'))
    const first = board.serverError.value
    await board.createTask(new File(['x'], 'a.xlsx'))
    const second = board.serverError.value
    expect(first).toEqual({ message: '无空闲得物设备' })
    expect(second).toEqual(first)
    expect(second).not.toBe(first)
  })
})

describe('下载结果', () => {
  it('500：解析 Blob 错误体 message，走右侧通知', async () => {
    mockApi({ search: () => pageOf([task(1, undefined, { status: 'finish' })], 1, 1) })
    const board = useTaskBoard()
    await settle()

    getMock.mockRejectedValueOnce(err500('缺少结果', true))
    await board.downloadResult(board.tasks.value[0]!)
    expect(board.serverError.value).toEqual({ message: '缺少结果' })
    expect(board.downloadError.value).toBeNull()
    expect(board.downloading.value).toBe(false)
  })

  it('非 500 失败：按钮下方通用提示', async () => {
    mockApi({ search: () => pageOf([task(1, undefined, { status: 'finish' })], 1, 1) })
    const board = useTaskBoard()
    await settle()

    getMock.mockRejectedValueOnce(new Error('Network Error'))
    await board.downloadResult(board.tasks.value[0]!)
    expect(board.downloadError.value).toBe('下载失败')
    expect(board.serverError.value).toBeNull()
  })
})
