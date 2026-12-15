<script setup lang="ts">
const data = defineModel<Record<string, any>>({ required: true })
</script>

<template>
  <div>
    <label class="text-xs text-gray-400 block mb-1">执行日期</label>
    <input v-model="data.date" type="date" class="input w-full" />
    <p class="text-xs text-gray-400 mt-1">选择过去的日期会立即生成待办</p>
  </div>
</template>
