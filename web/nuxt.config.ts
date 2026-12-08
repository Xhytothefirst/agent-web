// https://nuxt.com/docs/api/configuration/nuxt-config
export default defineNuxtConfig({
  compatibilityDate: '2026-12-06',
  devtools: { enabled: true },
  // element-plus 深层导入的 style/css.mjs 含裸 .css 导入：SSR 外部化时 Node 无法加载，
  // transpile 使其进入 vite ssr.noExternal，由 Vite 处理（dev 与生产均适用）
  build: { transpile: ['element-plus'] },
  // routeRules 代理会缓冲 SSE（响应头不刷新，EventSource 永远 CONNECTING），
  // 改用 nitro devProxy（http-proxy，流式转发）——design D5 的备选方案。
  nitro: {
    devProxy: {
      '/task': { target: 'http://localhost:1323/task', changeOrigin: true }
    }
  }
})
