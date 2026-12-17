<script setup lang="ts">
import { computed } from 'vue'
import { getScheduleTypeDef } from './registry'

const props = defineProps<{ type: string }>()
const data = defineModel<Record<string, any>>({ required: true })
const def = computed(() => getScheduleTypeDef(props.type))
</script>

<template>
  <component :is="def.fieldComponent" v-model="data" />
</template>
