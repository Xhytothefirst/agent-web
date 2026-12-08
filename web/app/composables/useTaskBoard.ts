import { computed, reactive, ref, watch } from 'vue'
import { useEventSource } from '@vueuse/core'
import { api, serverErrorMessage } from '../utils/api'
import { applyCreated, applyEvent, applyInfo, parseFilename, reconcile, sortTasks } from '../utils/taskStore'
import type { ApiResp, SseTaskEvent, Task } from '../types/task'

/**
 * 任务看板状态：Map 唯一事实源 + 派生排序 + taskId 锚定选中。
 * 全推送零轮询：SSE 驱动状态/排序/进度；选中切换拉 info（Redis 快照）；
 * 首次 OPEN 与每次重连拉 search 对账。
 */
export function useTaskBoard() {
  const tasks = reactive(new Map<number, Task>())
  const sorted = computed(() => sortTasks(tasks.values()))
  const selectedId = ref<number | null>(null)
  const selected = computed(() =>
    selectedId.value != null ? tasks.get(selectedId.value) ?? null : null,
  )
  const downloadError = ref<string | null>(null)
  const downloading = ref(false)
  const uploading = ref(false)
  const createError = ref<string | null>(null)
  /** 后端 500 的 message；app.vue watch 后右侧弹 ElNotification（3s 自动消失）。
   * 每次置为新对象，连续相同 message 也能再次触发 */
  const serverError = ref<{ message: string } | null>(null)

  const { data, status } = useEventSource('/task/sse', ['task'], {
    autoReconnect: { retries: -1, delay: 2000 },
  })

  // SSE 增量更新
  watch(data, (raw) => {
    if (!raw) return
    try {
      applyEvent(tasks, JSON.parse(raw) as SseTaskEvent)
    } catch {
      /* 忽略畸形事件 */
    }
  })

  async function loadList() {
    try {
      const resp = await api.get<ApiResp<Task[]>>('/task/search')
      reconcile(tasks, resp.data.data ?? [])
      // 初始加载后默认选中排序后的第一个任务
      if (selectedId.value == null && sorted.value.length > 0) {
        selectedId.value = sorted.value[0]!.id
      }
    } catch (e) {
      // 保留本地状态；500 时右侧弹通知
      const msg = await serverErrorMessage(e)
      if (msg) serverError.value = { message: msg }
    }
  }

  // 初始加载：挂载即拉（客户端）。go-sse 首个事件才刷新响应头，OPEN 可能延迟，
  // 不能把首屏加载 gated 在 OPEN 上（spec：页面初始化即加载）。
  if (typeof window !== 'undefined') void loadList()

  // 重连（CLOSED→OPEN）全量对账
  watch(status, (s, prev) => {
    if (s === 'OPEN' && prev === 'CLOSED') void loadList()
  })

  // 选中切换（含默认选中）→ 拉 info 渲染 Redis 进度；失败保留本地
  watch(selectedId, async (id) => {
    if (id == null) return
    try {
      const resp = await api.get<ApiResp<Task>>(`/task/info/${id}`)
      applyInfo(tasks, id, resp.data.data?.progress ?? null)
    } catch (e) {
      // 保留本地已知进度；500 时右侧弹通知
      const msg = await serverErrorMessage(e)
      if (msg) serverError.value = { message: msg }
    }
  })

  function select(id: number) {
    serverError.value = null
    selectedId.value = id
  }

  /** 创建任务：上传→幂等 upsert→自动选中；500 右侧弹通知，其他失败左侧通用提示（spec：任务创建） */
  async function createTask(file: File) {
    uploading.value = true
    createError.value = null
    serverError.value = null
    try {
      const form = new FormData()
      form.append('file', file)
      // 单独放宽超时：大文件上传+统计可能超过全局 10s
      const resp = await api.post<ApiResp<Task>>('/task/start', form, { timeout: 120_000 })
      const created = resp.data.data
      if (!created) throw new Error('empty response')
      applyCreated(tasks, created)
      select(created.id)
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
    sorted,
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
