<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from '@/i18n'
import { useAuthStore } from '@/stores/auth'
import { api } from '@/api/client'
import { useConfirm } from '@/composables/useConfirm'
import { useToast } from '@/composables/useToast'
import { useErrorHandler } from '@/composables/useErrorHandler'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import LoadingSpinner from '@/components/LoadingSpinner.vue'
import ImageWithFallback from '@/components/ImageWithFallback.vue'
import PageHeader from '@/components/PageHeader.vue'
import PageContainer from '@/components/PageContainer.vue'
import NotificationEventSettingsModal from '@/components/NotificationEventSettingsModal.vue'
import type { Family } from '@/types'

const { t } = useI18n()
const router = useRouter()
const toast = useToast()
const { error, setError, clearError } = useErrorHandler()
const auth = useAuthStore()
const families = ref<Family[]>([])
const loading = ref(true)
const showCreate = ref(false)
const notificationSettingsModalRef = ref<InstanceType<typeof NotificationEventSettingsModal> | null>(null)
const familyName = ref('')
const inviteCode = ref('')

function favId(): string | null {
  return auth.user?.default_family_id || null
}

async function toggleFav(familyId: string) {
  const newId = favId() === familyId ? null : familyId
  try {
    await api.put('/users/me', { default_family_id: newId })
    if (auth.user) auth.user.default_family_id = newId || undefined
  } catch { /* */ }
}

const sortedFamilies = computed(() => {
  return [...families.value].sort((a, b) => {
    if (a.id === favId()) return -1
    if (b.id === favId()) return 1
    return 0
  })
})

onMounted(async () => {
  loading.value = true
  try { families.value = await api.get<Family[]>('/users/me/families') } catch { /* */ }
  loading.value = false
})

const hasCreatedFamily = computed(() =>
  families.value.some(f => f.created_by === auth.user?.id)
)

async function createFamily() {
  clearError()
  try {
    const f = await api.post<Family>('/families', { name: familyName.value })
    families.value.push(f)
    familyName.value = ''
    showCreate.value = false
    toast.success(t('family.created'))
  } catch (e: any) { setError(e) }
}

async function joinFamily() {
  clearError()
  try {
    await api.post('/families/join', { invite_code: inviteCode.value })
    inviteCode.value = ''
    families.value = await api.get<Family[]>('/users/me/families')
    toast.success(t('family.joined'))
  } catch (e: any) { setError(e) }
}

async function leaveFamily(family: Family) {
  if (!await useConfirm(t('family.leaveConfirm'))) return
  try {
    await api.post('/families/' + family.id + '/leave')
    families.value = families.value.filter(f => f.id !== family.id)
    if (favId() === family.id) toggleFav(family.id)
    toast.success(t('family.left'))
  } catch (e: any) { setError(e) }
}

async function archiveFamily(family: Family) {
  if (!await useConfirm(t('family.archiveConfirm'))) return
  try {
    await api.delete('/families/' + family.id)
    family.archived = true
    toast.success(t('family.archived'))
  } catch (e: any) { setError(e) }
}

async function restoreFamily(family: Family) {
  try {
    await api.post('/families/' + family.id + '/restore')
    family.archived = false
    toast.success(t('family.restored'))
  } catch (e: any) { setError(e) }
}
</script>

<template>
  <PageContainer>
    <PageHeader :title="t('familyManage.heading')">
      <template #actions>
        <button class="btn-secondary" data-testid="notification-settings-btn-family" @click="notificationSettingsModalRef?.open()">🔔 {{ t('settingsPage.notificationConfigButton') }}</button>
        <button v-if="!hasCreatedFamily" class="btn-primary" data-testid="family-create-toggle" @click="showCreate = !showCreate">
          {{ showCreate ? t('home.cancel') : '+ ' + t('home.createFamily') }}
        </button>
      </template>
    </PageHeader>

      <LoadingSpinner :text="t('app.loading')" v-if="loading" />
      <div v-if="!loading">
        <div v-if="showCreate" class="card mb-4 flex flex-col sm:flex-row gap-2">
          <input v-model="familyName" data-testid="family-name-input" class="input flex-1" :placeholder="t('home.familyName')" @keyup.enter="createFamily" />
          <button class="btn-primary" data-testid="family-create-submit" @click="createFamily">{{ t('home.create') }}</button>
        </div>

        <div class="card mb-4 flex flex-col sm:flex-row gap-2">
          <input v-model="inviteCode" class="input flex-1" :placeholder="t('home.joinByCode')" @keyup.enter="joinFamily" />
          <button class="btn-primary" @click="joinFamily">{{ t('home.join') }}</button>
        </div>

        <ErrorDisplay :error="error" @close="clearError" />

        <div v-if="families.length === 0" class="empty-state">
          {{ t('home.noFamily') }}
        </div>

        <div class="grid grid-cols-[repeat(auto-fill,minmax(280px,1fr))] gap-3">
          <div
            v-for="f in sortedFamilies" :key="f.id"
            data-testid="family-card"
            class="card relative overflow-hidden group"
          >
            <span v-if="f.created_by === auth.user?.id" class="absolute top-2 left-2 z-10 px-2 py-0.5 rounded text-xs bg-primary/90 text-white font-medium">Owner</span>
            <span v-if="f.archived" class="absolute top-2 left-2 z-10 px-2 py-0.5 rounded text-xs bg-gray-500 text-white font-medium" :class="f.created_by === auth.user?.id ? 'ml-16' : ''">📦 {{ t('family.archived') }}</span>

            <!-- Favorite star -->
            <div class="absolute top-2 right-2 z-10 flex items-center gap-1">
              <span v-if="favId() === f.id" class="text-xs text-yellow-600 dark:text-yellow-400 font-medium">{{ t('familyManage.defaultFamily') }}</span>
              <button
                class="w-7 h-7 flex items-center justify-center rounded-full bg-white/80 dark:bg-gray-900/80 hover:bg-yellow-100 transition-colors"
                @click="toggleFav(f.id)"
                :title="favId() === f.id ? t('home.unfavorite') : t('home.favorite')"
              >
                <span v-if="favId() === f.id" class="text-yellow-500 text-lg">★</span>
                <span v-else class="text-gray-300 dark:text-gray-600 text-lg group-hover:text-yellow-400 transition-colors">☆</span>
              </button>
            </div>

            <!-- Thumbnail -->
            <ImageWithFallback
              :image-id="f.cover_image_id"
              :fallback-text="f.name"
              class="mb-3 -mx-4 -mt-4 rounded-t-lg"
              rounded="rounded-t-lg"
            />

            <div class="flex items-center justify-between">
              <button class="font-medium dark:text-gray-200 hover:text-primary transition-colors text-left" @click="auth.switchFamily(f.id); router.push('/family')">
                {{ f.name }}
              </button>
              <span class="text-xs text-gray-400">{{ t('home.inviteCodePrefix') }}{{ f.invite_code }}</span>
            </div>

            <div class="flex items-center gap-2 mt-3 pt-3 border-t dark:border-gray-700">
              <button
                class="flex-1 btn-primary text-xs"
                :class="f.archived ? 'opacity-50' : ''"
                data-testid="family-enter-btn"
                @click="auth.switchFamily(f.id); router.push('/family')"
              >
                🚀 {{ t('familyManage.enter') }}
              </button>
              <button
                v-if="f.created_by === auth.user?.id && f.archived"
                class="btn-secondary text-xs"
                @click="restoreFamily(f)"
              >
                {{ t('family.restore') }}
              </button>
              <button
                v-if="f.created_by === auth.user?.id && !f.archived"
                class="btn-secondary text-xs"
                @click="archiveFamily(f)"
              >
                📦 {{ t('family.archive') }}
              </button>
              <button
                v-if="f.created_by !== auth.user?.id"
                class="btn-secondary text-xs"
                @click="leaveFamily(f)"
              >
                {{ t('family.leaveFamily') }}
              </button>
            </div>
          </div>
        </div>

      </div>
    <NotificationEventSettingsModal
      ref="notificationSettingsModalRef"
      module-id="family"
      :events="['family_join_request', 'family_join_result']"
      title-key="settingsPage.familyNotificationTitle"
      hint-key="settingsPage.familyNotificationHint"
    />
  </PageContainer>
</template>
