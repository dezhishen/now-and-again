<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from '@/i18n'
import WebhookFormFields from '@/components/WebhookFormFields.vue'
import {
  validateWebhookForm,
  webhookValidationErrorKey,
  type WebhookForm,
} from '@/composables/useWebhookForm'

const props = withDefaults(defineProps<{
  form: WebhookForm | null
  tasks?: { id: string; name: string }[]
  showExcluded?: boolean
  editing?: boolean
  saving?: boolean
  error?: string | null
}>(), {
  tasks: () => [],
  showExcluded: false,
  editing: false,
  saving: false,
  error: null,
})

const emit = defineEmits<{
  'update:form': [value: WebhookForm]
  close: []
  save: [value: WebhookForm]
}>()

const { t } = useI18n()
const localError = ref<string | null>(null)

watch(() => props.form, () => {
  localError.value = null
})

const displayError = computed(() => {
  if (props.error) return props.error
  return localError.value || ''
})

function onFormUpdate(value: WebhookForm) {
  emit('update:form', value)
}

function close() {
  if (props.saving) return
  emit('close')
}

function submit() {
  if (!props.form) return
  const err = validateWebhookForm(props.form)
  if (err) {
    const key = webhookValidationErrorKey(err)
    localError.value = key ? t(key) : err
    return
  }
  localError.value = null
  emit('save', props.form)
}
</script>

<template>
  <Teleport to="body">
    <div
      v-if="form"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/40"
      data-testid="webhook-modal"
      @click.self="close"
    >
      <div class="bg-white dark:bg-gray-800 rounded-xl shadow-xl p-6 w-full max-w-lg mx-4 max-h-[90vh] overflow-y-auto" v-esc="close">
        <h3 class="text-lg font-semibold mb-4 dark:text-gray-200">
          {{ editing ? t('webhook.editTitle') : t('webhook.addTitle') }}
        </h3>

        <p v-if="displayError" class="mb-3 text-xs text-danger rounded-lg border border-red-200 dark:border-red-900 bg-red-50 dark:bg-red-900/20 px-3 py-2" data-testid="webhook-error">
          {{ displayError }}
        </p>

        <WebhookFormFields
          :form="form"
          :tasks="tasks"
          :show-excluded="showExcluded"
          @update:form="onFormUpdate"
        />

        <div class="flex gap-2 justify-end mt-4">
          <button type="button" class="btn-secondary text-sm" data-testid="webhook-cancel" :disabled="saving" @click="close">
            {{ t('webhook.cancel') }}
          </button>
          <button type="button" class="btn-primary text-sm" data-testid="webhook-save" :disabled="saving" @click="submit">
            {{ saving ? t('webhook.saving') : t('webhook.save') }}
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>
