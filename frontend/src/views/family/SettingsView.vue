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
import PageHeader from '@/components/PageHeader.vue'
import PageContainer from '@/components/PageContainer.vue'
import FamilyWebhookManager from '@/components/FamilyWebhookManager.vue'
import NotificationChannelManager from '@/components/NotificationChannelManager.vue'
import NotificationSettingEditor from '@/components/NotificationSettingEditor.vue'
import { ApiRequestError } from '@/types'
import type { Family } from '@/types'

const router = useRouter()
  const { t } = useI18n()
  const auth = useAuthStore()
const familyId = () => auth.activeFamilyId || ''

// Reload data when this tab becomes active
const refreshKey = inject<Ref<string>>('refreshKey', ref(''))
watch(refreshKey, (newVal) => { if (newVal === 'settings') withLoading(async () => { await loadFamily() }) })

const family = ref<Family | null>(null)
const { loading, withLoading } = useLoading()
const editName = ref('')
const editTimezone = ref('Asia/Shanghai')
const saving = ref(false)
const saved = ref(false)
const timezoneSaving = ref(false)
const timezoneSaved = ref(false)
const integrationTab = ref<'webhooks' | 'notifications'>('webhooks')
const { error, setError, clearError } = useErrorHandler()
const timezoneOptions = computed(() => Array.from(new Set([getDeviceTimezone(), ...COMMON_TIMEZONES])))

async function loadFamily() {
  try {
    family.value = await api.get<Family>('/families/' + familyId())
    editName.value = family.value.name
    editTimezone.value = family.value.timezone || 'Asia/Shanghai'
  } catch { /* */ }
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
  <PageContainer>
    <PageHeader :title="t('settingsPage.heading')" :subtitle="t('settingsPage.subtitle')" />

    <ErrorDisplay :error="error" @close="clearError" />
    <LoadingSpinner :text="t('app.loading')" v-if="loading" />
    <div v-else class="grid grid-cols-1 lg:grid-cols-3 gap-5 items-start">
      <!-- Left column: family profile and danger zone -->
      <div class="lg:col-span-1 space-y-5">
        <section class="card">
          <h2 class="text-sm font-semibold text-gray-700 dark:text-gray-200 mb-4">{{ t('settingsPage.basicSection') }}</h2>

          <!-- Invite Code -->
          <div class="pb-4 border-b border-gray-100 dark:border-gray-700">
            <p class="text-xs font-medium text-gray-500 dark:text-gray-400 mb-2">{{ t('dashboard.inviteCode') }}</p>
            <div class="flex items-center gap-2">
              <code class="flex-1 min-w-0 truncate bg-gray-100 dark:bg-gray-700 px-3 py-2 rounded-lg font-mono text-sm select-all dark:text-gray-200">{{ family?.invite_code }}</code>
              <button
                class="btn-primary text-sm whitespace-nowrap"
                @click="copyInviteCode"
              >{{ copied ? t('dashboard.copied') : t('dashboard.copy') }}</button>
            </div>
            <p class="text-xs text-gray-400 mt-2">{{ t('dashboard.inviteCodeHint') }}</p>
          </div>

          <!-- Family Name -->
          <div class="py-4 border-b border-gray-100 dark:border-gray-700">
            <label class="block text-xs font-medium text-gray-500 dark:text-gray-400 mb-2">{{ t('settingsPage.name') }}</label>
            <div class="flex gap-2">
              <input v-model="editName" class="input flex-1 min-w-0" :placeholder="t('settingsPage.namePlaceholder')" @keyup.enter="saveName" />
              <button :disabled="saving" class="btn-primary text-sm whitespace-nowrap" @click="saveName">
                {{ saving ? t('app.saving') : saved ? t('settingsPage.saved') : t('settingsPage.save') }}
              </button>
            </div>
          </div>

          <!-- Family timezone -->
          <div class="pt-4">
            <label class="block text-xs font-medium text-gray-500 dark:text-gray-400 mb-2">{{ t('settingsPage.timezone') }}</label>
            <div class="flex gap-2">
              <input
                v-model="editTimezone"
                data-testid="family-timezone-input"
                list="family-timezone-options"
                class="input flex-1 min-w-0"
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
        </section>

        <!-- Danger Zone -->
        <section class="card border border-red-200 dark:border-red-900">
          <h2 class="text-sm font-semibold text-danger mb-3">{{ t('settingsPage.dangerZone') }}</h2>
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <p class="text-sm font-medium text-gray-700 dark:text-gray-200">{{ t('settingsPage.deleteFamily') }}</p>
              <p class="text-xs text-gray-400 mt-1">{{ t('settingsPage.deleteWarning') }}</p>
            </div>
            <button class="btn-danger text-sm whitespace-nowrap" @click="deleteFamily">{{ t('settingsPage.deleteFamily') }}</button>
          </div>
        </section>
      </div>

      <!-- Right column: integrations and notification channels -->
      <div class="lg:col-span-2">
        <section class="card">
          <div class="mb-4">
            <h2 class="text-sm font-semibold text-gray-700 dark:text-gray-200">{{ t('settingsPage.integrationsSection') }}</h2>
            <p class="text-xs text-gray-400 mt-1">{{ t('settingsPage.integrationsHint') }}</p>
          </div>

          <div class="tabs mb-5">
            <button
              type="button"
              class="tab"
              :class="{ active: integrationTab === 'webhooks' }"
              data-testid="settings-integrations-tab-webhooks"
              @click="integrationTab = 'webhooks'"
            >
              {{ t('settingsPage.webhooksTab') }}
            </button>
            <button
              type="button"
              class="tab"
              :class="{ active: integrationTab === 'notifications' }"
              data-testid="settings-integrations-tab-notifications"
              @click="integrationTab = 'notifications'"
            >
              {{ t('settingsPage.notificationsTab') }}
            </button>
          </div>

          <div v-if="integrationTab === 'webhooks'">
            <FamilyWebhookManager />
          </div>

          <div v-else class="space-y-6">
            <NotificationChannelManager />
            <div class="border-t border-gray-100 dark:border-gray-700 pt-5">
              <NotificationSettingEditor scope="family" />
            </div>
          </div>
        </section>
      </div>
    </div>
  </PageContainer>
</template>
