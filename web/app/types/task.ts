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
  createdAt?: string | null
  /** "2006-01-02 15:04:05" 格式，可直接字典序比较；null 视为最旧 */
  updatedAt: string | null
  /** start | finish */
  status: string
  progress: TaskProgress | null
}

/** SSE 命名事件 task 的载荷（后端 SseResp） */
export interface SseTaskEvent {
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
