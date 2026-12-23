<script setup lang="ts">
import {computed, inject, onMounted, ref, type Ref, watch} from 'vue'
import { useAuthStore } from '@/stores/auth'
import { useI18n } from '@/i18n'
import { useConfirm } from '@/composables/useConfirm'
import { api } from '@/api/client'
import LoadingSpinner from '@/components/LoadingSpinner.vue'
import { useToast } from '@/composables/useToast'
import { useLoading } from '@/composables/useLoading'
import { useErrorHandler } from '@/composables/useErrorHandler'
import { copyWithToast } from '@/composables/useClipboard'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import PageHeader from '@/components/PageHeader.vue'
import PageContainer from '@/components/PageContainer.vue'
import type { FamilyGroup, ApiKey } from '@/types'
import IcsAuthFields from './icsAuthFields/IcsAuthFields.vue'
import { getIcsAuthDef, getIcsAuthTypes, getDefaultIcsAuthType } from './icsAuthRegistry'

const { t } = useI18n()
const ICS_AUTH_TYPES = getIcsAuthTypes()
  const auth = useAuthStore()

interface IcsFeed {
  id: string; family_id: string; name: string; description?: string
  filter_days: number; filter_group_id?: string; filter_type: string
  auth_type: string; app_username?: string; api_key_prefix?: string
  ics_url: string; enabled: boolean; created_at: string
}

const familyId = () => auth.activeFamilyId || ''

// Reload data when this tab becomes active
const refreshKey = inject<Ref<string>>('refreshKey', ref(''))
watch(refreshKey, (newVal) => { if (newVal === 'ics') withLoading(async () => { await loadFeeds(); await loadGroups(); await loadApiKeys() }) })

const feeds = ref<IcsFeed[]>([])
const groups = ref<FamilyGroup[]>([])
const apiKeys = ref<ApiKey[]>([])
const searchQuery = ref('')
const page = ref(1)
const PAGE_SIZE = 10
const { loading, withLoading } = useLoading()
const toast = useToast()
const { error, setError, clearError } = useErrorHandler()

// Form state

// Form state
const showForm = ref(false)
const editingFeed = ref<IcsFeed | null>(null)
const feedName = ref('')
const feedDesc = ref('')
const feedDays = ref(7)
const feedGroupID = ref('')
const feedAuthType = ref<string>(getDefaultIcsAuthType())
const feedApiKeyID = ref('')
const feedAppPass = ref('')

const baseUrl = window.location.origin

// ─── Embed calendar ─────────────────────────────────────────────
const showEmbed = ref(false)
const embedApiKey = ref('')
const embedGroupID = ref('')
const embedRefresh = ref(30)  // default 30 seconds
const embedCopied = ref(false)

const embedUrl = computed(() => {
  let url = `${baseUrl}/calendar/${familyId()}?key=${embedApiKey.value || 'YOUR_API_KEY'}`
  if (embedGroupID.value) url += `&group_id=${embedGroupID.value}`
  if (embedRefresh.value > 0) url += `&refresh=${embedRefresh.value}`
  return url
})

const embedCode = computed(() => {
  return `<embed src="${embedUrl.value}" width="100%" height="600" type="text/html" style="border:1px solid #ddd;border-radius:8px" />`
})

const filteredFeeds = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return feeds.value
  return feeds.value.filter((feed) => {
    const group = groups.value.find(g => g.id === feed.filter_group_id)
    return [
      feed.name,
      feed.description || '',
      feed.auth_type === 'basic' ? 'basic auth 用户名密码' : 'api key',
      getAuthLabel(feed),
      group?.name || '',
      String(feed.filter_days),
    ].join(' ').toLowerCase().includes(q)
  })
})
const totalPages = computed(() => Math.max(1, Math.ceil(filteredFeeds.value.length / PAGE_SIZE)))
const pagedFeeds = computed(() => filteredFeeds.value.slice((page.value - 1) * PAGE_SIZE, page.value * PAGE_SIZE))
const pages = computed(() => {
  const result: number[] = []
  const start = Math.max(1, page.value - 2)
  const end = Math.min(totalPages.value, page.value + 2)
  for (let i = start; i <= end; i++) result.push(i)
  return result
})
const showingText = computed(() => {
  const from = (page.value - 1) * PAGE_SIZE + 1
  const to = Math.min(page.value * PAGE_SIZE, filteredFeeds.value.length)
  return `${t('ics.showingFrom')} ${from}-${to} ${t('ics.showingOf')} ${filteredFeeds.value.length}`
})
watch(searchQuery, () => { page.value = 1 })
watch(totalPages, (total) => { if (page.value > total) page.value = total })

function goToPage(p: number) {
  if (p < 1 || p > totalPages.value) return
  page.value = p
}

function copyEmbed() {
  copyWithToast(embedCode.value, t('ics.copied'), t('ics.copyFailed')).then(() => {
    embedCopied.value = true
    setTimeout(() => { embedCopied.value = false }, 2000)
  })
}

onMounted(() => {
  withLoading(async () => {
    await loadFeeds()
    await loadGroups()
    await loadApiKeys()
  })
})

async function loadFeeds() {
  try { feeds.value = await api.get<IcsFeed[]>('/ics-feeds') } catch { feeds.value = [] }
}
async function loadGroups() {
  try { groups.value = await api.get<FamilyGroup[]>('/groups') } catch { groups.value = [] }
}
async function loadApiKeys() {
  try { apiKeys.value = await api.get<ApiKey[]>('/users/me/api-keys') } catch { apiKeys.value = [] }
}

function openCreate() {
  editingFeed.value = null
  resetForm()
  showForm.value = true
}
function openEdit(feed: IcsFeed) {
  editingFeed.value = feed
  feedName.value = feed.name
  feedDesc.value = feed.description || ''
  feedDays.value = feed.filter_days
  feedGroupID.value = feed.filter_group_id || ''
  feedAuthType.value = feed.auth_type
  feedApiKeyID.value = ''
  feedAppPass.value = ''
  showForm.value = true
}
function resetForm() {
  feedName.value = ''; feedDesc.value = ''; feedDays.value = 7
  feedGroupID.value = ''; feedAuthType.value = getDefaultIcsAuthType()
  feedApiKeyID.value = ''; feedAppPass.value = ''
}

async function saveFeed() {
  const body: any = {
    name: feedName.value,
    description: feedDesc.value,
    filter_days: feedDays.value,
    filter_group_id: feedGroupID.value,
    auth_type: feedAuthType.value,
  }
  getIcsAuthDef(feedAuthType.value).applyPayload(body, {
    apiKeyId: feedApiKeyID.value,
    appPassword: feedAppPass.value,
  })

  try {
    if (editingFeed.value) {
      await api.put('/ics-feeds/' + editingFeed.value.id, body)
      toast.success(t('ics.updated'))
    } else {
      await api.post('/ics-feeds', body)
      toast.success(t('ics.created'))
    }
    showForm.value = false
    await loadFeeds()
  } catch (e: any) { setError(e) }
}

async function deleteFeed(id: string) {
  if (!await useConfirm(t('ics.deleteConfirm'))) return
  try { await api.delete('/ics-feeds/' + id); await loadFeeds(); toast.success(t('ics.deleted')) } catch (e: any) { setError(e) }
}

function copyLink(url: string) {
  copyWithToast(url, t('ics.copyLinkDone'), t('ics.copyFailed'))
}

function getAuthLabel(feed: IcsFeed): string {
  return getIcsAuthDef(feed.auth_type).label(feed)
}

function getIcsUrl(feed: IcsFeed): string {
  return getIcsAuthDef(feed.auth_type).icsUrl(baseUrl + feed.ics_url, feed)
}

function getUsageHint(feed: IcsFeed): string {
  return getIcsAuthDef(feed.auth_type).usageHint(feed)
}
</script>

<template>
  <PageContainer :fluid="!showForm" :no-scroll="!showForm">
    <div :class="showForm ? '' : 'flex h-full min-h-0 flex-col p-4 sm:p-5 lg:p-6'">
    <PageHeader :title="t('nav.ics')">
      <template #actions>
        <button class="btn-primary" @click="openCreate">+ {{ t('ics.createFeed') }}</button>
        <button class="btn-secondary" @click="showEmbed = true">🖥️ {{ t('ics.embedBtn') }}</button>
      </template>
    </PageHeader>

    <LoadingSpinner :text="t('app.loading')" v-if="loading" />
    <template v-else>

    <!-- Guide -->
    <div v-if="feeds.length === 0 && !showForm" class="card mb-6 bg-blue-50 dark:bg-blue-900/20 border border-blue-200 dark:border-blue-800">
      <h3 class="font-bold text-blue-700 dark:text-blue-300 mb-2">📅 {{ t('ics.guide') }}</h3>
      <ol class="text-sm text-blue-600 dark:text-blue-400 space-y-1 list-decimal pl-4">
        <li>{{ t('ics.guideStep1') }}</li>
        <li>{{ t('ics.guideStep2') }}</li>
        <li>{{ t('ics.guideStep3') }}</li>
      </ol>
    </div>

    <!-- Create/Edit Form -->
    <div v-if="showForm" class="card mb-6 space-y-3">
      <h3 class="font-bold dark:text-gray-200">{{ editingFeed ? t('ics.editFeed') : t('ics.createFeedTitle') }}</h3>

      <ErrorDisplay :error="error" @close="clearError" />

      <div>
        <label class="form-label">{{ t('ics.feedName') }}</label>
        <input v-model="feedName" class="input" :placeholder="t('ics.feedNamePlaceholder')" />
      </div>
      <div>
        <label class="form-label">{{ t('ics.description') }}</label>
        <input v-model="feedDesc" class="input" :placeholder="t('ics.descPlaceholder')" />
      </div>
      <div class="grid grid-cols-2 gap-3">
        <div>
          <label class="form-label">{{ t('ics.filterDays') }}</label>
          <input v-model.number="feedDays" type="number" class="input" min="1" max="365" />
        </div>
        <div>
          <label class="form-label">{{ t('ics.filterGroup') }}</label>
          <select v-model="feedGroupID" class="input">
            <option value="">{{ t('ics.all') }}</option>
            <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
          </select>
        </div>
      </div>

      <!-- Auth Type -->
      <div>
        <label class="form-label">{{ t('ics.authType') }}</label>
        <div class="flex gap-3">
          <label v-for="a in ICS_AUTH_TYPES" :key="a.type" class="flex items-center gap-1 text-sm cursor-pointer">
            <input type="radio" v-model="feedAuthType" :value="a.type" class="accent-primary" />
            <span class="dark:text-gray-300">{{ a.optionLabel(t) }}</span>
          </label>
        </div>
      </div>

      <IcsAuthFields
        v-model:api-key-id="feedApiKeyID"
        v-model:app-password="feedAppPass"
        :auth-type="feedAuthType"
        :api-keys="apiKeys"
        :base-url="baseUrl"
      />

      <div class="flex gap-2">
        <button class="btn-primary" @click="saveFeed">{{ editingFeed ? t('ics.save') : t('ics.create') }}</button>
        <button class="btn-secondary" @click="showForm = false">{{ t('ics.cancel') }}</button>
      </div>
    </div>

    <!-- Search -->
    <div v-if="feeds.length > 0" class="mb-3 flex-shrink-0">
      <input
        v-model="searchQuery"
        data-testid="ics-search"
        type="search"
        class="input max-w-xs"
        :placeholder="t('ics.searchPlaceholder')"
      />
    </div>

    <!-- Feed List -->
    <div v-if="feeds.length > 0" :class="showForm ? '' : 'flex min-h-0 flex-1 flex-col'">
      <div
        data-testid="ics-list"
        :class="showForm ? 'space-y-3' : 'min-h-0 flex-1 space-y-3 overflow-y-auto pr-1'"
      >
      <div
        v-for="feed in pagedFeeds"
        :key="feed.id"
        data-testid="ics-feed-card"
        class="card"
      >
        <div class="flex items-start justify-between gap-3">
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2">
              <span class="font-medium dark:text-gray-200">{{ feed.name }}</span>
              <span v-if="!feed.enabled" class="text-xs text-gray-400">{{ t('ics.disabled') }}</span>
            </div>
            <p v-if="feed.description" class="text-xs text-gray-400 mt-0.5">{{ feed.description }}</p>
            <div class="flex flex-wrap items-center gap-2 mt-1.5">
              <span class="badge badge-muted">
                {{ feed.filter_days }} {{ t('ics.days') }}
              </span>
              <span class="text-xs text-gray-400">
                {{ getAuthLabel(feed) }}
              </span>
            </div>
            <!-- URL -->
            <div class="mt-2 space-y-1">
              <div class="flex items-center gap-2 bg-gray-50 dark:bg-gray-800 rounded px-2 py-1.5">
                <code class="text-xs text-primary break-all flex-1">{{ getIcsUrl(feed) }}</code>
                <button class="btn-secondary text-xs flex-shrink-0" @click="copyLink(getIcsUrl(feed))">{{ t('ics.copy') }}</button>
              </div>
              <p class="text-xs text-gray-500">{{ getUsageHint(feed) }}</p>
            </div>
          </div>
          <div class="flex gap-1 flex-shrink-0">
            <button class="btn-ghost text-xs" @click="openEdit(feed)">{{ t('ics.edit') }}</button>
            <button class="btn-ghost text-xs text-danger hover:bg-red-50 dark:hover:bg-red-900/30" @click="deleteFeed(feed.id)">{{ t('ics.delete') }}</button>
          </div>
        </div>
      </div>

      <div v-if="filteredFeeds.length === 0" class="empty-state">{{ t('ics.noResults') }}</div>
      </div>

      <div v-if="totalPages > 1" class="flex flex-shrink-0 items-center justify-between pt-3 text-sm">
        <span class="text-gray-400">{{ showingText }}</span>
        <div class="flex gap-1">
          <button
            data-testid="ics-page-prev"
            class="px-2 py-1 border rounded dark:border-gray-600 disabled:opacity-30"
            :disabled="page <= 1"
            @click="goToPage(page - 1)"
          >‹</button>
          <button
            v-for="p in pages" :key="p"
            :data-testid="`ics-page-${p}`"
            class="px-2 py-1 border rounded dark:border-gray-600"
            :class="p === page ? 'bg-primary text-white border-primary' : ''"
            @click="goToPage(p)"
          >{{ p }}</button>
          <button
            data-testid="ics-page-next"
            class="px-2 py-1 border rounded dark:border-gray-600 disabled:opacity-30"
            :disabled="page >= totalPages"
            @click="goToPage(page + 1)"
          >›</button>
        </div>
      </div>
    </div>
    </template>
    </div>

    <!-- Embed Modal -->
    <div v-if="showEmbed" class="modal-overlay" v-esc="() => showEmbed = false">
      <div class="modal-panel max-w-lg">
        <div class="modal-header mb-4">
          <h3 class="modal-title">🖥️ {{ t('ics.embedTitle') }}</h3>
          <button class="btn-icon" @click="showEmbed = false">✕</button>
        </div>
        <p class="text-xs text-gray-400 mb-4">{{ t('ics.embedDesc') }}</p>

        <div class="space-y-3">
          <div>
            <label class="text-xs text-gray-400 block mb-1">{{ t('ics.apiKeyLabel') }}</label>
            <input v-model="embedApiKey" class="input" :placeholder="t('ics.apiKeyPlaceholder')" />
          </div>
          <div>
            <label class="text-xs text-gray-400 block mb-1">筛选小组（可选）</label>
            <select v-model="embedGroupID" class="input text-sm">
              <option value="">全部</option>
              <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
            </select>
          </div>
          <div>
            <label class="text-xs text-gray-400 block mb-1">{{ t('ics.autoRefresh') }}</label>
            <select v-model="embedRefresh" class="input">
              <option :value="0">{{ t('ics.off') }}</option>
              <option :value="30">{{ t('ics.seconds30') }}</option>
              <option :value="60">{{ t('ics.minute1') }}</option>
              <option :value="120">{{ t('ics.minute2') }}</option>
              <option :value="300">{{ t('ics.minute5') }}</option>
            </select>
          </div>

          <div>
            <label class="text-xs text-gray-400 block mb-1">{{ t('ics.embedCode') }}</label>
            <div class="flex gap-2">
              <code class="flex-1 bg-gray-100 dark:bg-gray-700 px-3 py-2 rounded-lg text-xs font-mono break-all select-all dark:text-gray-200">{{ embedCode }}</code>
              <button class="px-4 py-2 rounded-lg bg-primary text-white text-sm font-medium hover:opacity-90 transition-opacity whitespace-nowrap" @click="copyEmbed">
                {{ embedCopied ? t('ics.copied') : t('ics.copy') }}
              </button>
            </div>
          </div>

          <div class="bg-gray-50 dark:bg-gray-800 rounded-lg p-3">
            <p class="text-xs text-gray-400 mb-1">{{ t('ics.previewUrl') }}</p>
            <a :href="embedUrl" target="_blank" class="text-xs text-primary hover:underline break-all">{{ embedUrl }}</a>
          </div>
        </div>
      </div>
    </div>
  </PageContainer>
</template>
