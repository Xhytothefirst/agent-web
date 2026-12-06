// https://nuxt.com/docs/api/configuration/nuxt-config
export default defineNuxtConfig({
  compatibilityDate: '2026-12-06',
  devtools: { enabled: true },
  // routeRules 代理会缓冲 SSE（响应头不刷新，EventSource 永远 CONNECTING），
  // 改用 nitro devProxy（http-proxy，流式转发）——design D5 的备选方案。
  nitro: {
    devProxy: {
      '/task': { target: 'http://localhost:1323/task', changeOrigin: true }
    }
  }
})
