<script setup lang="ts">
import { setScheduleInterval } from '../scheduleData'

const data = defineModel<Record<string, any>>({ required: true })

function onInput(event: Event) {
  setScheduleInterval(data.value, (event.target as HTMLInputElement).value)
}
</script>

<template>
  <div>
    <label class="text-xs text-gray-400 block mb-1">间隔天数</label>
    <input type="number" :value="data.days?.[0] || data.days || 1" class="input w-20" placeholder="天数" min="1" @input="onInput" />
  </div>
</template>
