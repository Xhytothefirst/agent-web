import axios from 'axios'

/** 同源请求经 Nuxt routeRules 代理到后端 :1323 */
export const api = axios.create({
  baseURL: '/',
  timeout: 10000,
})
