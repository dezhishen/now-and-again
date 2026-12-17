<script setup lang="ts">
import {computed, inject, onMounted, ref, type Ref, watch} from 'vue'
import { useAuthStore } from '@/stores/auth'
import { useRouter } from 'vue-router'
import { useI18n } from '@/i18n'
import { api } from '@/api/client'
import LoadingSpinner from '@/components/LoadingSpinner.vue'
import { useLoading } from '@/composables/useLoading'
import { useConfirm } from '@/composables/useConfirm'
import { useErrorHandler } from '@/composables/useErrorHandler'
import { copyWithToast } from '@/composables/useClipboard'
import { COMMON_TIMEZONES, getDeviceTimezone, isValidTimezone } from '@/composables/timezone'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import WebhookListEditor from '@/components/WebhookListEditor.vue'
import NotificationChannelManager from '@/components/NotificationChannelManager.vue'
import { formToWebhookInput, validateWebhookForms, webhooksToForms, type WebhookForm } from '@/composables/useWebhookForm'
import { ApiRequestError } from '@/types'
import type { Family, Task, Webhook } from '@/types'

const router = useRouter()
  const { t } = useI18n()
  const auth = useAuthStore()
const familyId = () => auth.activeFamilyId || ''

// Reload data when this tab becomes active
const refreshKey = inject<Ref<string>>('refreshKey', ref(''))
watch(refreshKey, (newVal) => { if (newVal === 'settings') withLoading(async () => { await loadFamily(); await loadWebhooks() }) })

const family = ref<Family | null>(null)
const { loading, withLoading } = useLoading()
const editName = ref('')
const editTimezone = ref('Asia/Shanghai')
const saving = ref(false)
const saved = ref(false)
const timezoneSaving = ref(false)
const timezoneSaved = ref(false)
const webhookForms = ref<WebhookForm[]>([])
const webhookTasks = ref<{ id: string; name: string }[]>([])
const webhooksSaving = ref(false)
const webhooksSaved = ref(false)
const { error, setError, clearError } = useErrorHandler()
const timezoneOptions = computed(() => Array.from(new Set([getDeviceTimezone(), ...COMMON_TIMEZONES])))

async function loadFamily() {
  try {
    family.value = await api.get<Family>('/families/' + familyId())
    editName.value = family.value.name
    editTimezone.value = family.value.timezone || 'Asia/Shanghai'
  } catch { /* */ }
}

async function loadWebhooks() {
  try {
    const hooks = await api.get<Webhook[]>('/family-webhooks')
    webhookForms.value = webhooksToForms(Array.isArray(hooks) ? hooks : [])
  } catch { webhookForms.value = [] }
  try {
    const tasks = await api.get<Task[]>('/tasks')
    webhookTasks.value = (Array.isArray(tasks) ? tasks : []).map(task => ({ id: task.id, name: task.name }))
    const existing = new Set(webhookTasks.value.map(task => task.id))
    webhookForms.value = webhookForms.value.map(form => ({
      ...form,
      excluded_task_ids: form.excluded_task_ids.filter(id => existing.has(id)),
    }))
  } catch { webhookTasks.value = [] }
}

async function saveWebhooks() {
  const validation = validateWebhookForms(webhookForms.value)
  if (validation) {
    setError(new ApiRequestError({ code: 'VALIDATION_ERROR', summary: validation }, 400))
    return
  }
  webhooksSaving.value = true
  clearError()
  webhooksSaved.value = false
  try {
    const saved = await api.put<Webhook[]>('/family-webhooks', {
      webhooks: webhookForms.value.map(formToWebhookInput),
    })
    webhookForms.value = webhooksToForms(Array.isArray(saved) ? saved : [])
    webhooksSaved.value = true
    setTimeout(() => { webhooksSaved.value = false }, 2000)
  } catch (e: any) {
    setError(e)
  } finally { webhooksSaving.value = false }
}

async function saveTimezone() {
  if (!isValidTimezone(editTimezone.value)) {
    setError(new ApiRequestError({ code: 'VALIDATION_ERROR', summary: t('settingsPage.timezoneInvalid') }, 400))
    return
  }
  timezoneSaving.value = true
  clearError()
  timezoneSaved.value = false
  try {
    await api.patch('/families/' + familyId(), { timezone: editTimezone.value })
    if (family.value) family.value.timezone = editTimezone.value
    timezoneSaved.value = true
    setTimeout(() => { timezoneSaved.value = false }, 2000)
  } catch (e: any) {
    setError(e)
    editTimezone.value = family.value?.timezone || 'Asia/Shanghai'
  } finally { timezoneSaving.value = false }
}

onMounted(async () => {
  loading.value = true
  await loadFamily()
  await loadWebhooks()
  loading.value = false
})

async function saveName() {
  saving.value = true
  clearError()
  saved.value = false
  try {
    await api.patch('/families/' + familyId(), { name: editName.value })
    if (family.value) family.value.name = editName.value
    saved.value = true
    setTimeout(() => { saved.value = false }, 2000)
  } catch (e: any) {
    setError(e)
    editName.value = family.value?.name || ''
  } finally { saving.value = false }
}

async function deleteFamily() {
  if (!await useConfirm(t('settingsPage.deleteConfirm'))) return
  try {
    await api.delete('/families/' + familyId())
    router.push('/')
  } catch (e: any) { setError(e) }
}

const copied = ref(false)
async function copyInviteCode() {
  if (!family.value?.invite_code) return
  await copyWithToast(family.value.invite_code, t('dashboard.copied'), t('dashboard.copyFailed'))
  copied.value = true
  setTimeout(() => { copied.value = false }, 2000)
}
</script>

<template>
  <div class="max-w-xl">

    <ErrorDisplay :error="error" @close="clearError" />
    <LoadingSpinner :text="t('app.loading')" v-if="loading" />
    <template v-else>
    <!-- Invite Code -->
    <div class="card mb-4">
      <p class="text-gray-400 text-sm mb-1">{{ t('dashboard.inviteCode') }}</p>
      <div class="flex items-center gap-3">
        <code class="flex-1 bg-gray-100 dark:bg-gray-700 px-3 py-2 rounded-lg font-mono text-center select-all dark:text-gray-200">{{ family?.invite_code }}</code>
        <button
          class="px-3 py-2 rounded-lg bg-primary text-white text-sm hover:opacity-90 transition-opacity whitespace-nowrap"
          @click="copyInviteCode"
        >{{ copied ? t('dashboard.copied') : t('dashboard.copy') }}</button>
      </div>
    </div>

    <!-- Family Name -->
    <div class="card mb-4">
      <label class="text-sm text-gray-400 mb-2 block">{{ t('settingsPage.name') }}</label>
      <div class="flex gap-2">
        <input v-model="editName" class="input flex-1" :placeholder="t('settingsPage.namePlaceholder')" @keyup.enter="saveName" />
        <button :disabled="saving" class="btn-primary text-sm whitespace-nowrap" @click="saveName">
          {{ saving ? t('app.saving') : saved ? t('settingsPage.saved') : t('settingsPage.save') }}
        </button>
      </div>
    </div>

    <!-- Family timezone -->
    <div class="card mb-4">
      <label class="text-sm text-gray-400 mb-2 block">{{ t('settingsPage.timezone') }}</label>
      <div class="flex gap-2">
        <input
          v-model="editTimezone"
          data-testid="family-timezone-input"
          list="family-timezone-options"
          class="input flex-1"
          @keyup.enter="saveTimezone"
        />
        <datalist id="family-timezone-options">
          <option v-for="tz in timezoneOptions" :key="tz" :value="tz" />
        </datalist>
        <button :disabled="timezoneSaving" class="btn-primary text-sm whitespace-nowrap" @click="saveTimezone">
          {{ timezoneSaving ? t('app.saving') : timezoneSaved ? t('settingsPage.timezoneSaved') : t('settingsPage.timezoneSave') }}
        </button>
      </div>
      <p class="text-xs text-gray-400 mt-2">{{ t('settingsPage.timezoneHint') }}</p>
    </div>

    <!-- Family Webhooks -->
    <div class="card mb-4">
      <label class="text-sm text-gray-400 mb-2 block">{{ t('settingsPage.familyWebhooks') }}</label>
      <p class="text-xs text-gray-400 mb-3">{{ t('settingsPage.familyWebhooksHint') }}</p>
      <WebhookListEditor v-model="webhookForms" :show-excluded="true" :tasks="webhookTasks" />
      <div class="flex justify-end mt-3">
        <button
          class="btn-primary text-sm whitespace-nowrap"
          data-testid="family-webhooks-save"
          :disabled="webhooksSaving"
          @click="saveWebhooks"
        >
          {{ webhooksSaving ? t('app.saving') : webhooksSaved ? t('settingsPage.webhooksSaved') : t('settingsPage.saveWebhooks') }}
        </button>
      </div>
    </div>

    <!-- Notification Channels -->
    <div class="card mb-4">
      <label class="text-sm text-gray-400 mb-2 block">{{ t('settingsPage.notificationChannels') }}</label>
      <p class="text-xs text-gray-400 mb-3">{{ t('settingsPage.notificationChannelsHint') }}</p>
      <NotificationChannelManager />
    </div>

    <!-- Danger Zone -->
    <div class="card border border-red-200 dark:border-red-900">
      <p class="text-sm font-medium text-danger mb-1">{{ t('settingsPage.deleteFamily') }}</p>
      <p class="text-xs text-gray-400 mb-3">{{ t('settingsPage.deleteWarning') }}</p>
      <button class="btn-danger text-sm" @click="deleteFamily">{{ t('settingsPage.deleteFamily') }}</button>
    </div>
    </template>
  </div>
</template>
