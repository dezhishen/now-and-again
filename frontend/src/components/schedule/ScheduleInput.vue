<script setup lang="ts">
import { useI18n } from '@/i18n'
import { getScheduleTypes } from './registry'
import ScheduleDataFields from './ScheduleDataFields.vue'

const { t } = useI18n()

const SCHEDULE_TYPES = getScheduleTypes()

const scheduleType = defineModel<string>('scheduleType', { default: 'daily' })
const scheduleData = defineModel<Record<string, any>>('scheduleData', {
  default: () => ({ time: '09:00' }),
})
</script>

<template>
  <div class="space-y-3">
    <div>
      <label class="text-xs text-gray-400 block mb-1">调度方式</label>
      <select v-model="scheduleType" class="w-full rounded-md border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-700 px-3 py-2 text-sm">
        <option v-for="s in SCHEDULE_TYPES" :key="s.value" :value="s.value">{{ t(s.labelKey) }}</option>
      </select>
    </div>
    <div>
      <label class="text-xs text-gray-400 block mb-1">触发时间</label>
      <input v-model="scheduleData.time" type="time" class="w-full rounded-md border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-700 px-3 py-2 text-sm" />
    </div>
    <ScheduleDataFields v-model="scheduleData" :type="scheduleType" />
  </div>
</template>
