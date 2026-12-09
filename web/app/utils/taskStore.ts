import type { SseTaskEvent, Task, TaskProgress } from '../types/task'

/**
 * SSE 页内 patch：只更新已缓存的任务，不插入、不排序、不写 updatedAt。
 * 顺序由服务端 created_at 决定，事件时间戳不再参与任何判断。
 */
export function applyEvent(tasks: Map<number, Task>, ev: SseTaskEvent): void {
  const existing = tasks.get(ev.taskId)
  if (!existing) return
  if (ev.status) existing.status = ev.status
  if (ev.progress) existing.progress = ev.progress
  if (ev.taskName) existing.name = ev.taskName
}

/**
 * 选中任务回填：info 接口同时返回状态与进度，以服务端为准。
 * 进度缺失（Redis 无快照）时保留本地已知值。
 */
export function applyInfo(
  tasks: Map<number, Task>,
  id: number,
  info: Pick<Task, 'status' | 'progress'> | null,
): void {
  const existing = tasks.get(id)
  if (!existing || !info) return
  if (info.status) existing.status = info.status
  if (info.progress) {
    // 防御缺字段：旧快照可能缺 current（omitempty 历史数据），缺失按 0 渲染，防 NaN
    const progress = info.progress as Partial<TaskProgress>
    existing.progress = { current: progress.current ?? 0, total: progress.total ?? 0 }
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
