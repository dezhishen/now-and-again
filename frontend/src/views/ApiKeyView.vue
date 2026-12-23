<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { useI18n } from '@/i18n'
import type { I18nKey } from '@/i18n'
import { api } from '@/api/client'
import LoadingSpinner from '@/components/LoadingSpinner.vue'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import PageHeader from '@/components/PageHeader.vue'
import PageContainer from '@/components/PageContainer.vue'
import { useErrorHandler } from '@/composables/useErrorHandler'
import { copyWithToast } from '@/composables/useClipboard'
import { getScopeGroupAction, getScopeGroups } from '@/composables/useScopeGroups'
import type { ApiKey } from '@/types'

const { t } = useI18n()

const keys = ref<ApiKey[]>([])
const loading = ref(true)
const searchQuery = ref('')
const page = ref(1)
const PAGE_SIZE = 10
const showCreate = ref(false)
const newName = ref('')
const newScopes = ref('')
const newExpires = ref('')
const { error, setError, clearError } = useErrorHandler()
const creating = ref(false)
const createdKey = ref<string | null>(null)

const SCOPE_OPTIONS: { groupKey: I18nKey; items: { value: string; labelKey: I18nKey }[] }[] = [
  { groupKey: 'apiKey.scope.family', items: [
    { value: 'family:read', labelKey: 'apiKey.scope.familyRead' },
    { value: 'family:write', labelKey: 'apiKey.scope.familyWrite' },
    { value: 'family:admin', labelKey: 'apiKey.scope.familyAdmin' },
  ]},
  { groupKey: 'apiKey.scope.floorPlan', items: [
    { value: 'floorplan:read', labelKey: 'apiKey.scope.floorPlanRead' },
    { value: 'floorplan:write', labelKey: 'apiKey.scope.floorPlanWrite' },
  ]},
  { groupKey: 'apiKey.scope.task', items: [
    { value: 'task:read', labelKey: 'apiKey.scope.taskRead' },
    { value: 'task:write', labelKey: 'apiKey.scope.taskWrite' },
  ]},
  { groupKey: 'apiKey.scope.ics', items: [
    { value: 'ics:read', labelKey: 'apiKey.scope.icsRead' },
  ]},
  { groupKey: 'apiKey.scope.user', items: [
    { value: 'user:read', labelKey: 'apiKey.scope.userRead' },
  ]},
  { groupKey: 'apiKey.scope.admin', items: [
    { value: 'admin:read', labelKey: 'apiKey.scope.adminRead' },
    { value: 'admin:write', labelKey: 'apiKey.scope.adminWrite' },
  ]},
]

const SCOPE_LABELS: Record<string, I18nKey> = {}
for (const g of SCOPE_OPTIONS) {
  for (const s of g.items) {
    SCOPE_LABELS[s.value] = s.labelKey
  }
}

const scopeGroups = getScopeGroups()

const filteredKeys = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return keys.value
  return keys.value.filter((k) => {
    const scopeText = (k.scopes || [])
      .map((s) => `${s} ${SCOPE_LABELS[s] ? t(SCOPE_LABELS[s]) : ''}`)
      .join(' ')
    return `${k.name} ${k.key_prefix} ${scopeText}`.toLowerCase().includes(q)
  })
})
const totalPages = computed(() => Math.max(1, Math.ceil(filteredKeys.value.length / PAGE_SIZE)))
const pagedKeys = computed(() => filteredKeys.value.slice((page.value - 1) * PAGE_SIZE, page.value * PAGE_SIZE))
const pages = computed(() => {
  const result: number[] = []
  const start = Math.max(1, page.value - 2)
  const end = Math.min(totalPages.value, page.value + 2)
  for (let i = start; i <= end; i++) result.push(i)
  return result
})
const showingText = computed(() => {
  const from = (page.value - 1) * PAGE_SIZE + 1
  const to = Math.min(page.value * PAGE_SIZE, filteredKeys.value.length)
  return `${t('apiKey.showingFrom')} ${from}-${to} ${t('apiKey.showingOf')} ${filteredKeys.value.length}`
})

watch(searchQuery, () => { page.value = 1 })
watch(totalPages, (total) => { if (page.value > total) page.value = total })

function goToPage(p: number) {
  if (p < 1 || p > totalPages.value) return
  page.value = p
}

onMounted(async () => { loading.value = true; await load(); loading.value = false })

async function load() {
  try { keys.value = await api.get<ApiKey[]>('/users/me/api-keys') } catch { keys.value = [] }
}

function toggleScope(scope: string) {
  const current = newScopes.value ? newScopes.value.split(',').map(s => s.trim()).filter(Boolean) : []
  const groupAction = getScopeGroupAction(scope)
  if (groupAction) {
    newScopes.value = groupAction.Apply(current).join(', ')
    return
  }
  const idx = current.indexOf(scope)
  if (idx >= 0) current.splice(idx, 1)
  else current.push(scope)
  newScopes.value = current.join(', ')
}

async function create() {
  if (creating.value) return
  creating.value = true
  clearError()
  try {
    const scopes = newScopes.value ? newScopes.value.split(',').map(s => s.trim()).filter(Boolean) : undefined
    const body: any = { name: newName.value }
    if (scopes && scopes.length > 0) body.scopes = scopes
    if (newExpires.value) body.expires_at = new Date(newExpires.value).toISOString()

    const res = await api.post<{ api_key: ApiKey; message: string }>('/users/me/api-keys', body)
    createdKey.value = res.api_key.raw_key || null
    newName.value = ''; newScopes.value = ''; newExpires.value = ''
    await load()
  } catch (e: any) { setError(e) }
  finally { creating.value = false }
}

async function revoke(id: string) {
  try {
    await api.delete('/users/me/api-keys/' + id)
    await load()
  } catch (e: any) { setError(e) }
}

async function copyKey() {
  if (!createdKey.value) return
  await copyWithToast(createdKey.value, t('apiKey.copied'), t('apiKey.copyFailed'))
  createdKey.value = null
}
</script>

<template>
  <PageContainer>
    <PageHeader title="API Keys" :subtitle="t('apiKey.description')" />

    <ErrorDisplay :error="error" @close="clearError" />

    <LoadingSpinner :text="t('app.loading')" v-if="loading" />
    <template v-else>

    <!-- Show just-created key -->
    <div v-if="createdKey" class="card mb-4 border border-yellow-300 dark:border-yellow-700 bg-yellow-50 dark:bg-yellow-900/20">
      <p class="text-sm font-medium text-yellow-800 dark:text-yellow-300 mb-2">⚠️ {{ t('apiKey.created') }}</p>
      <code class="block bg-white dark:bg-gray-800 px-3 py-2 rounded text-sm break-all select-all mb-2">{{ createdKey }}</code>
      <button class="btn-primary text-xs" @click="copyKey">{{ t('apiKey.copyAndClose') }}</button>
    </div>

    <button class="btn-primary mb-4" @click="showCreate = !showCreate">{{ showCreate ? t('apiKey.cancel') : '+ ' + t('apiKey.createBtn') }}</button>

    <!-- Create form -->
    <div v-if="showCreate" class="card mb-4 space-y-3">
      <input v-model="newName" class="input" :placeholder="t('apiKey.namePlaceholder')" />
      <div>
        <p class="text-xs text-gray-400 mb-2">{{ t('apiKey.scopeLabel') }}</p>
        <!-- Quick shortcuts -->
        <div class="flex flex-wrap gap-1.5 mb-3">
          <button v-for="grp in scopeGroups" :key="grp.Id()"
            class="text-xs px-2.5 py-1 rounded border font-medium transition-colors"
            :class="newScopes.includes(grp.IndicatorScope()) ? 'bg-primary text-white border-primary' : 'border-gray-200 dark:border-gray-600 text-gray-500 dark:text-gray-400 hover:border-primary'"
            @click="toggleScope(grp.Id())"
          >{{ grp.Icon() + ' ' + t(grp.LabelKey()) }}</button>
        </div>
        <!-- Grouped scopes -->
        <div v-for="g in SCOPE_OPTIONS" :key="g.groupKey" class="mb-2">
          <p class="text-xs text-gray-500 mb-1">{{ t(g.groupKey) }}</p>
          <div class="flex flex-wrap gap-1">
            <button v-for="s in g.items" :key="s.value"
              class="text-xs px-2 py-1 rounded border transition-colors"
              :class="newScopes.includes(s.value) ? 'bg-primary text-white border-primary' : 'border-gray-200 dark:border-gray-600 text-gray-500 dark:text-gray-400 hover:border-primary'"
              @click="toggleScope(s.value)"
            >{{ t(s.labelKey) }}</button>
          </div>
        </div>
      </div>
      <div>
        <label class="form-label">{{ t('apiKey.expiresLabel') }}</label>
        <input v-model="newExpires" type="datetime-local" class="input" />
      </div>
      <button class="btn-primary" :disabled="!newName || creating" @click="create">{{ creating ? t('app.creating') : t('apiKey.create') }}</button>
    </div>

    <!-- Search -->
    <div class="mb-3">
      <input
        v-model="searchQuery"
        data-testid="apikey-search"
        type="search"
        class="input max-w-xs"
        :placeholder="t('apiKey.searchPlaceholder')"
      />
    </div>

    <!-- Key list (fixed-height area so pagination never moves) -->
    <div
      data-testid="apikey-list"
      :class="keys.length ? 'sm:h-[23.5rem]' : ''"
    >
      <div v-if="pagedKeys.length" class="grid grid-cols-1 sm:grid-cols-2 gap-2 content-start">
        <div
          v-for="k in pagedKeys"
          :key="k.id"
          data-testid="apikey-card"
          class="card !p-3 h-[68px] overflow-hidden"
        >
          <div class="flex items-center justify-between gap-2">
            <div class="min-w-0 flex items-center gap-2">
              <span class="font-medium text-sm truncate dark:text-gray-200">{{ k.name }}</span>
              <code class="text-xs text-gray-400 flex-shrink-0">{{ k.key_prefix }}...</code>
            </div>
            <button class="btn-ghost text-xs text-danger flex-shrink-0" @click="revoke(k.id)">{{ t('apiKey.revoke') }}</button>
          </div>
          <div class="flex gap-3 mt-1.5 text-xs text-gray-400 overflow-hidden whitespace-nowrap">
            <span v-if="k.scopes?.length" class="truncate">
              <span v-for="(s, i) in k.scopes" :key="s">
                <span v-if="i > 0">, </span>{{ SCOPE_LABELS[s] ? t(SCOPE_LABELS[s]) : s }}
              </span>
            </span>
            <span v-else class="text-primary font-medium flex-shrink-0">{{ t('apiKey.allScopes') }}</span>
            <span v-if="k.expires_at" class="flex-shrink-0">{{ t('apiKey.expires') }}{{ new Date(k.expires_at).toLocaleDateString() }}</span>
            <span v-else class="flex-shrink-0">{{ t('apiKey.never') }}</span>
            <span v-if="k.last_used_at" class="flex-shrink-0">{{ t('apiKey.lastUsed') }}{{ new Date(k.last_used_at).toLocaleDateString() }}</span>
          </div>
        </div>
      </div>

      <div v-if="filteredKeys.length === 0 && !showCreate" class="empty-state">
        {{ searchQuery.trim() ? t('apiKey.noResults') : t('apiKey.empty') }}
      </div>
    </div>

    <!-- Pagination -->
    <div v-if="totalPages > 1" class="flex items-center justify-between pt-3 text-sm">
      <span class="text-gray-400">{{ showingText }}</span>
      <div class="flex gap-1">
        <button
          data-testid="apikey-page-prev"
          class="px-2 py-1 border rounded dark:border-gray-600 disabled:opacity-30"
          :disabled="page <= 1"
          @click="goToPage(page - 1)"
        >‹</button>
        <button
          v-for="p in pages" :key="p"
          :data-testid="`apikey-page-${p}`"
          class="px-2 py-1 border rounded dark:border-gray-600"
          :class="p === page ? 'bg-primary text-white border-primary' : ''"
          @click="goToPage(p)"
        >{{ p }}</button>
        <button
          data-testid="apikey-page-next"
          class="px-2 py-1 border rounded dark:border-gray-600 disabled:opacity-30"
          :disabled="page >= totalPages"
          @click="goToPage(page + 1)"
        >›</button>
      </div>
    </div>
    </template>
  </PageContainer>
</template>
