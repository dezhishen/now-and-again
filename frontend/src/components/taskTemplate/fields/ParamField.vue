<script setup lang="ts">
import { computed } from 'vue'
import type { TemplateParameter } from '@/types'
import { getParamFieldComponent, getParamTypeDef } from '../paramRegistry'

const props = defineProps<{
  param: TemplateParameter
  locations?: { id: string; name: string }[]
  groups?: { id: string; name: string }[]
}>()
const value = defineModel<any>({ required: true })
const component = computed(() => getParamFieldComponent(props.param.type))
const inputType = computed(() => getParamTypeDef(props.param.type).inputType(props.param))
</script>

<template>
  <component
    :is="component"
    v-model="value"
    :param="param"
    :input-type="inputType"
    :locations="locations"
    :groups="groups"
  />
</template>
