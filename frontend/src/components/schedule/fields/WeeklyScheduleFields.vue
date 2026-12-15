<script setup lang="ts">
import { toggleScheduleDay } from '../scheduleData'

const data = defineModel<Record<string, any>>({ required: true })
const WEEKDAYS = ['一', '二', '三', '四', '五', '六', '日']

function toggle(day: number) {
  toggleScheduleDay(data.value, day)
}
</script>

<template>
  <div>
    <label class="text-xs text-gray-400 block mb-1">选择星期</label>
    <div class="flex flex-wrap gap-1">
      <button v-for="(name, i) in WEEKDAYS" :key="i"
        type="button"
        class="text-xs px-2 py-1 rounded border transition-colors"
        :class="(data.days || []).includes(i + 1) ? 'bg-primary text-white border-primary' : 'border-gray-200 dark:border-gray-600 dark:text-gray-400'"
        @click="toggle(i + 1)">{{ name }}</button>
    </div>
  </div>
</template>
