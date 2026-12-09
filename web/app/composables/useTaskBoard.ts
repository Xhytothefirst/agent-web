import { computed, reactive, ref, watch } from 'vue'
import { useEventSource } from '@vueuse/core'
import { api, serverErrorMessage } from '../utils/api'
import { applyEvent, applyInfo, parseFilename } from '../utils/taskStore'
import type { ApiResp, PageResult, SseTaskEvent, Task } from '../types/task'

/** 每页条数：与后端 PageParam 默认值一致 */
const PAGE_SIZE = 10
/** 创建事件的刷新合并窗口 */
const REFRESH_DEBOUNCE_MS = 200

/**
 * 任务看板状态：服务端顺序的分页窗口 + 选中任务。
 * - pageIds 决定列表成员与顺序，前端不排序；
 * - cache = 当前页 ∪ 选中任务，只做字段 patch；
 * - SSE：create 触发当前页刷新，progress/finish 只 patch 页内任务；
 * - 显式导航（初始/翻页/创建）选中新页第一条，后台刷新与重连保持选中。
 */
export function useTaskBoard() {
  const cache = reactive(new Map<number, Task>())
  const pageIds = ref<number[]>([])
  const tasks = computed(() =>
    pageIds.value
      .map((id) => cache.get(id))
      .filter((t): t is Task => t != null),
  )

  const page = ref(1)
  const pageSize = PAGE_SIZE
  const total = ref(0)
  const loading = ref(false)
  const selectedId = ref<number | null>(null)
  const selected = computed(() =>
    selectedId.value != null ? cache.get(selectedId.value) ?? null : null,
  )

  const downloadError = ref<string | null>(null)
  const downloading = ref(false)
  const uploading = ref(false)
  const createError = ref<string | null>(null)
  /** 后端 500 的 message；app.vue watch 后右侧弹 ElNotification（3s 自动消失）。
   * 每次置为新对象，连续相同 message 也能再次触发 */
  const serverError = ref<{ message: string } | null>(null)

  /** 只接受最新一次加载的响应：翻页/后台刷新/重连/创建跳页都可能并发 */
  let loadSeq = 0

  async function loadPage(p: number, opts: { selectFirst?: boolean } = {}) {
    const seq = ++loadSeq
    loading.value = true
    try {
      const resp = await api.get<ApiResp<PageResult<Task>>>('/task/search', {
        params: { page: p, pageSize },
      })
      if (seq !== loadSeq) return
      const data = resp.data.data
      const list = data?.list ?? []
      const nextPage = data?.page ?? p
      const nextTotal = data?.total ?? 0

      // 整页替换：成员 = 当前页 ∪ 选中任务；status 单调（终态不回退），进度按 id 保留
      const next = new Map<number, Task>()
      for (const t of list) {
        const local = cache.get(t.id)
        next.set(t.id, {
          ...t,
          status: local?.status === 'finish' ? 'finish' : t.status,
          progress: local?.progress ?? t.progress ?? null,
        })
      }
      if (selectedId.value != null && !next.has(selectedId.value)) {
        const kept = cache.get(selectedId.value)
        if (kept) next.set(selectedId.value, kept)
      }
      cache.clear()
      for (const [id, t] of next) cache.set(id, t)

      pageIds.value = list.map((t) => t.id)
      page.value = nextPage
      total.value = nextTotal

      // 页码越界（offset 分页下 total 变小）：收敛到最后一页
      if (list.length === 0 && nextTotal > 0 && p > 1) {
        const last = Math.max(1, Math.ceil(nextTotal / pageSize))
        if (last !== p) {
          await loadPage(last, opts)
          return
        }
      }

      if (total.value === 0) {
        selectedId.value = null
        return
      }
      if (opts.selectFirst) {
        const first = pageIds.value[0]
        if (first != null) select(first)
      }
    } catch (e) {
      if (seq !== loadSeq) return
      const msg = await serverErrorMessage(e)
      if (msg) serverError.value = { message: msg }
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  async function loadInfo(id: number) {
    try {
      const resp = await api.get<ApiResp<Task>>(`/task/info/${id}`)
      const info = resp.data.data
      if (info) applyInfo(cache, id, info)
    } catch (e) {
      // 保留本地已知状态；500 时右侧弹通知
      const msg = await serverErrorMessage(e)
      if (msg) serverError.value = { message: msg }
    }
  }

  const { data, status } = useEventSource('/task/sse', ['task'], {
    autoReconnect: { retries: -1, delay: 2000 },
  })

  // 创建事件合并刷新：在飞时只排队一次
  let refreshTimer: ReturnType<typeof setTimeout> | null = null
  let refreshInFlight = false
  let refreshQueued = false

  function scheduleRefresh() {
    if (refreshTimer) clearTimeout(refreshTimer)
    refreshTimer = setTimeout(() => {
      refreshTimer = null
      void runRefresh()
    }, REFRESH_DEBOUNCE_MS)
  }

  async function runRefresh() {
    if (refreshInFlight) {
      refreshQueued = true
      return
    }
    refreshInFlight = true
    try {
      await loadPage(page.value)
    } finally {
      refreshInFlight = false
      if (refreshQueued) {
        refreshQueued = false
        void runRefresh()
      }
    }
  }

  // SSE：create 刷新当前页；progress/finish 只 patch 已缓存任务，页外丢弃
  watch(data, (raw) => {
    if (!raw) return
    let ev: SseTaskEvent
    try {
      ev = JSON.parse(raw) as SseTaskEvent
    } catch {
      return
    }
    if (ev.event === 'create') {
      // 本端上传中：交给创建成功后的跳页刷新，避免重复请求
      if (uploading.value) return
      scheduleRefresh()
      return
    }
    if (ev.event !== 'progress' && ev.event !== 'finish') return
    applyEvent(cache, ev)
  })

  // 初始加载：挂载即拉（客户端）。go-sse 首个事件才刷新响应头，OPEN 可能延迟，
  // 不能把首屏加载 gated 在 OPEN 上（spec：页面初始化即加载）。
  if (typeof window !== 'undefined') void loadPage(1, { selectFirst: true })

  // 重连（CLOSED→OPEN）：重取当前页校正列表，并对选中任务补一次 info（断线期间的进度丢失）
  watch(status, (s, prev) => {
    if (s === 'OPEN' && prev === 'CLOSED') {
      void loadPage(page.value)
      if (selectedId.value != null) void loadInfo(selectedId.value)
    }
  })

  // 选中切换（含默认选中）→ 拉 info 回填状态与进度；失败保留本地
  watch(selectedId, (id) => {
    if (id == null) return
    void loadInfo(id)
  })

  function select(id: number) {
    serverError.value = null
    selectedId.value = id
  }

  function goToPage(p: number) {
    void loadPage(p, { selectFirst: true })
  }

  /** 创建任务：上传 → 跳回第 1 页刷新 → 选中新任务；500 右侧弹通知，其他失败左侧通用提示 */
  async function createTask(file: File) {
    uploading.value = true
    createError.value = null
    serverError.value = null
    try {
      const form = new FormData()
      form.append('file', file)
      // 单独放宽超时：大文件上传+统计可能超过全局 10s
      await api.post<ApiResp<Task>>('/task/start', form, { timeout: 120_000 })
      await loadPage(1, { selectFirst: true })
    } catch (e) {
      const msg = await serverErrorMessage(e)
      if (msg) serverError.value = { message: msg }
      else createError.value = '创建失败'
    } finally {
      uploading.value = false
    }
  }

  /** finish 任务结果下载：axios blob → a[download]；500 右侧弹通知，其他失败按钮下方提示 */
  async function downloadResult(task: Task) {
    downloading.value = true
    downloadError.value = null
    serverError.value = null
    try {
      const resp = await api.get(`/task/target-file/${task.id}`, { responseType: 'blob' })
      const disposition = resp.headers['content-disposition'] as string | undefined
      const filename = parseFilename(disposition, `${task.name || 'task'}-结果`)
      const url = URL.createObjectURL(resp.data as Blob)
      const a = document.createElement('a')
      a.href = url
      a.download = filename
      document.body.appendChild(a)
      a.click()
      a.remove()
      URL.revokeObjectURL(url)
    } catch (e) {
      const msg = await serverErrorMessage(e)
      if (msg) serverError.value = { message: msg }
      else downloadError.value = '下载失败'
    } finally {
      downloading.value = false
    }
  }

  return {
    tasks,
    page,
    pageSize,
    total,
    loading,
    goToPage,
    selectedId,
    selected,
    select,
    createTask,
    uploading,
    createError,
    serverError,
    status,
    downloadResult,
    downloadError,
    downloading,
  }
}
