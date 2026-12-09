<script setup lang="ts">
import { watch } from 'vue'
// 深层按需导入：走完整入口会引入 @popperjs/core（npm 别名依赖），
// nitro SSR 外部化后运行时解析不到导致页面 500
import ElNotification from 'element-plus/es/components/notification/index'
import 'element-plus/es/components/notification/style/css'

const {
  tasks,
  page,
  pageSize,
  total,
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
} = useTaskBoard()

// 后端 500 → 右侧通知，3 秒后自动消失
watch(serverError, (err) => {
  if (!err) return
  ElNotification({
    title: '错误',
    message: err.message,
    type: 'error',
    position: 'top-right',
    duration: 3000,
  })
})
</script>

<template>
  <main class="board">
    <TaskList
      :tasks="tasks"
      :selected-id="selectedId"
      :uploading="uploading"
      :create-error="createError"
      :page="page"
      :page-size="pageSize"
      :total="total"
      @select="select"
      @create="createTask"
      @page-change="goToPage"
    />

    <section class="detail">
      <div class="detail-inner">
        <template v-if="selected">
          <h2 class="title">{{ selected.name }}</h2>
          <ProgressRing :progress="selected.progress" :status="selected.status" />

          <button
            v-if="selected.status === 'finish'"
            class="download"
            :disabled="downloading"
            @click="downloadResult(selected)"
          >
            {{ downloading ? '下载中…' : '下载结果文件' }}
          </button>
          <p v-if="downloadError" class="error">{{ downloadError }}</p>
        </template>
        <p v-else class="placeholder">
          {{ status === 'OPEN' ? '暂无任务' : '连接中…' }}
        </p>
      </div>
    </section>
  </main>
</template>

<style>
/* 全局 reset：body 默认 8px margin 会让定高 board 撑出页面滚动（D1） */
body {
  margin: 0;
}
</style>

<style scoped>
.board {
  display: flex;
  height: 100vh;
  height: 100dvh;
  font-family: system-ui, sans-serif;
  background: #fff;
}
.detail {
  flex: 1;
  overflow-y: auto;
  display: flex;
}
/* margin:auto 安全居中：内容矮时居中，超高时 margin 归 0 从顶部可滚（D3） */
.detail-inner {
  margin: auto;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1.25rem;
  padding: 2rem;
}
.title {
  font-size: 18px;
  font-weight: 600;
  color: #111827;
}
.download {
  padding: 0.5rem 1.25rem;
  border-radius: 8px;
  border: none;
  background: #2563eb;
  color: #fff;
  font-size: 14px;
  cursor: pointer;
}
.download:disabled {
  opacity: 0.6;
  cursor: default;
}
.error {
  color: #ef4444;
  font-size: 13px;
}
.placeholder {
  color: #9ca3af;
}
</style>
