<script setup lang="ts">
const {
  sorted,
  selectedId,
  selected,
  select,
  createTask,
  uploading,
  createError,
  status,
  downloadResult,
  downloadError,
  downloading,
} = useTaskBoard()
</script>

<template>
  <main class="board">
    <TaskList
      :tasks="sorted"
      :selected-id="selectedId"
      :uploading="uploading"
      :create-error="createError"
      @select="select"
      @create="createTask"
    />

    <section class="detail">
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
    </section>
  </main>
</template>

<style scoped>
.board {
  display: flex;
  min-height: 100vh;
  font-family: system-ui, sans-serif;
  background: #fff;
}
.detail {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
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
