<script setup lang="ts">
import { ref } from 'vue'
import { useI18n, type I18nKey } from '@/i18n'
import NotificationEventSettings from '@/components/NotificationEventSettings.vue'
import type { NotificationEventKey } from '@/types'

defineProps<{
  moduleId: string
  events: NotificationEventKey[]
  titleKey?: I18nKey
  hintKey?: I18nKey
}>()

const { t } = useI18n()
const open = ref(false)

function show() {
  open.value = true
}

function close() {
  open.value = false
}

defineExpose({ open: show, close })
</script>

<template>
  <Teleport to="body">
    <div
      v-if="open"
      class="modal-overlay"
      :data-testid="`notification-settings-modal-${moduleId}`"
      v-esc="close"
    >
      <div class="modal-panel max-w-3xl p-0 overflow-hidden flex flex-col max-h-[85vh]">
        <div class="modal-header px-4 py-3 border-b border-gray-100 dark:border-gray-700">
          <h3 class="modal-title">{{ titleKey ? t(titleKey) : t('settingsPage.notificationEvents') }}</h3>
          <button
            type="button"
            class="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300 text-lg"
            :data-testid="`notification-settings-close-${moduleId}`"
            @click="close"
          >✕</button>
        </div>
        <div class="flex-1 min-h-0 overflow-auto p-4">
          <NotificationEventSettings
            :module-id="moduleId"
            :events="events"
            :title-key="titleKey"
            :hint-key="hintKey"
          />
        </div>
      </div>
    </div>
  </Teleport>
</template>
