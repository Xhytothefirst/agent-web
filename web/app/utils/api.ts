import axios from 'axios'

/** 同源请求经 Nuxt routeRules 代理到后端 :1323 */
export const api = axios.create({
  baseURL: '/',
  timeout: 10000,
})

/**
 * 提取 500 响应中的后端 message（FailApiResp: {code:500, message}）。
 * 下载场景 responseType=blob，需先读文本再解析。
 * 非 500 返回 null；500 但解析不出 message 时回退通用提示。
 */
export async function serverErrorMessage(e: unknown): Promise<string | null> {
  if (!axios.isAxiosError(e) || e.response?.status !== 500) return null
  let body: unknown = e.response.data
  if (body instanceof Blob) {
    try {
      body = JSON.parse(await body.text())
    } catch {
      /* 保留通用回退 */
    }
  }
  const message = (body as { message?: unknown } | null)?.message
  return typeof message === 'string' && message ? message : '服务器错误（500）'
}
