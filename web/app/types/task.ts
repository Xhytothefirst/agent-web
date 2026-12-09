export interface TaskProgress {
  current: number
  total: number
}

/** 看板内的任务条目（REST TaskResp 与 SSE 事件合并后的本地状态） */
export interface Task {
  id: number
  uuid?: string
  name: string
  dataQuantity?: number
  /** "2006-01-02 15:04:05" 格式，列表按它展示与排序（顺序实际由服务端决定） */
  createdAt?: string | null
  /** 服务端仍返回，但已不参与排序、也不被 SSE 刷新 */
  updatedAt: string | null
  /** start | finish */
  status: string
  progress: TaskProgress | null
}

/** 后端分页响应包装 */
export interface PageResult<T> {
  page: number
  pageSize: number
  total: number
  list: T[]
}

/** SSE 事件类型：创建 / 进度推进 / 任务结束 */
export type SseEventKind = 'create' | 'progress' | 'finish'

/** SSE 命名事件 task 的载荷（后端 SseResp） */
export interface SseTaskEvent {
  event: SseEventKind
  taskId: number
  taskName: string
  status: string
  progress: TaskProgress
  updatedAt: string | null
}

/** 后端统一响应包装 */
export interface ApiResp<T> {
  code: number
  data: T
  message: string
}
