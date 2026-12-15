<script setup lang="ts">
import { toggleScheduleDay } from '../scheduleData'

const data = defineModel<Record<string, any>>({ required: true })
const MONTH_DAYS = Array.from({ length: 31 }, (_, i) => i + 1)

function toggle(day: number) {
  toggleScheduleDay(data.value, day)
}
</script>

<template>
  <div>
    <label class="text-xs text-gray-400 block mb-1">选择日期</label>
    <div class="flex flex-wrap gap-1">
      <button v-for="d in MONTH_DAYS" :key="d"
        type="button"
        class="text-xs w-7 h-7 rounded border transition-colors flex items-center justify-center"
        :class="(data.days || []).includes(d) ? 'bg-primary text-white border-primary' : 'border-gray-200 dark:border-gray-600 dark:text-gray-400'"
        @click="toggle(d)">{{ d }}</button>
    </div>
  </div>
</template>
