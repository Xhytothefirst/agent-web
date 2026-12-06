import type { Task, SseTaskEvent, TaskProgress } from '../types/task'

/**
 * 按 taskId 增量 upsert。
 * - 已存在：patch 状态、进度；taskName 非空才覆盖；updatedAt 非 null 才更新。
 * - 不存在：作为新条目插入（start 事件自带 name）。
 * 直接修改传入的 Map（Vue reactive Map 可追踪）。
 */
export function applyEvent(tasks: Map<number, Task>, ev: SseTaskEvent): void {
  const existing = tasks.get(ev.taskId)
  if (!existing) {
    tasks.set(ev.taskId, {
      id: ev.taskId,
      name: ev.taskName,
      status: ev.status,
      progress: ev.progress ?? null,
      updatedAt: ev.updatedAt,
    })
    return
  }
  if (ev.status) existing.status = ev.status
  if (ev.progress) existing.progress = ev.progress
  if (ev.taskName) existing.name = ev.taskName
  if (ev.updatedAt != null) existing.updatedAt = ev.updatedAt
}

/** 创建响应幂等 upsert：与 applyEvent 相同 patch 语义（SSE start 可能已先插入条目）。 */
export function applyCreated(tasks: Map<number, Task>, task: Task): void {
  const existing = tasks.get(task.id)
  if (!existing) {
    tasks.set(task.id, { ...task })
    return
  }
  if (task.status) existing.status = task.status
  if (task.progress) existing.progress = task.progress
  if (task.name) existing.name = task.name
  if (task.updatedAt != null) existing.updatedAt = task.updatedAt
}

/** 用 info 快照 patch 选中任务的进度（Redis 源）。失败/缺进度时调用方不应调用本函数。 */
export function applyInfo(tasks: Map<number, Task>, id: number, progress: TaskProgress | null): void {
  const existing = tasks.get(id)
  if (existing && progress) {
    // 防御缺字段：旧快照可能缺 current（omitempty 历史数据），缺失按 0 渲染，防 NaN
    existing.progress = { current: progress.current ?? 0, total: progress.total ?? 0 }
  }
}

/** updatedAt 倒序；null 视为最旧。返回新数组，不改原 Map。 */
export function sortTasks(tasks: Iterable<Task>): Task[] {
  return [...tasks].sort((a, b) => {
    const ta = a.updatedAt ?? ''
    const tb = b.updatedAt ?? ''
    if (ta !== tb) return ta < tb ? 1 : -1
    return b.id - a.id
  })
}

/**
 * 重连对账合并：以 taskId 为键，updatedAt 较新者胜（null 最旧）。
 * 服务端有而本地无 → 插入；本地有而服务端无 → 保留（可能是订阅后新事件）。
 * 服务端 search 不带进度，合并时保留本地已知进度。
 */
export function reconcile(tasks: Map<number, Task>, server: Task[]): void {
  for (const s of server) {
    const local = tasks.get(s.id)
    if (!local) {
      tasks.set(s.id, { ...s })
      continue
    }
    const localTime = local.updatedAt ?? ''
    const serverTime = s.updatedAt ?? ''
    const merged = serverTime >= localTime ? { ...s } : { ...local }
    // search 不带进度：保留本地已知进度
    if (!merged.progress) merged.progress = local.progress ?? s.progress ?? null
    tasks.set(s.id, merged)
  }
}

/** 解析 Content-Disposition 文件名：filename*=UTF-8'' 优先，回退 filename，再回退 fallback。 */
export function parseFilename(disposition: string | undefined, fallback: string): string {
  if (!disposition) return fallback
  const star = /filename\*\s*=\s*(?:UTF-8|utf-8)''([^;]+)/.exec(disposition)
  if (star?.[1]) {
    try {
      return decodeURIComponent(star[1].trim())
    } catch {
      /* 落回普通 filename */
    }
  }
  const quoted = /filename\s*=\s*"([^"]+)"/.exec(disposition)
  if (quoted?.[1]) return quoted[1]
  const plain = /filename\s*=\s*([^;]+)/.exec(disposition)
  if (plain?.[1]) return plain[1].trim()
  return fallback
}
