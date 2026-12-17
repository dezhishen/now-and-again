<script setup lang="ts">
import {computed, inject, onMounted, ref, type Ref, watch} from 'vue'
import { useI18n } from '@/i18n'
import { useAuthStore } from '@/stores/auth'
import { getFamilyRoleDef, getAssignableFamilyRoles, getDefaultFamilyRole } from '@/composables/useFamilyRoles'
import { api } from '@/api/client'
import LoadingSpinner from '@/components/LoadingSpinner.vue'
import { useLoading } from '@/composables/useLoading'
import { useConfirm } from '@/composables/useConfirm'
import { useErrorHandler } from '@/composables/useErrorHandler'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import PageHeader from '@/components/PageHeader.vue'
import PageContainer from '@/components/PageContainer.vue'
import type { FamilyMember, FamilyRole } from '@/types'

const { t } = useI18n()
const auth = useAuthStore()

// Reload data when this tab becomes active
const refreshKey = inject<Ref<string>>('refreshKey', ref(''))
watch(refreshKey, (newVal) => { if (newVal === 'members') withLoading(async () => { await loadMembers(); await loadRequests() }) })

const members = ref<FamilyMember[]>([])
const { loading: pageLoading, withLoading } = useLoading()
const requests = ref<FamilyMember[]>([])
const activeTab = ref<'members' | 'requests'>('members')
const { error, setError, clearError } = useErrorHandler()
const loading = ref<Record<string, boolean>>({})

const myRole = computed(() => {
  const me = members.value.find(m => m.user_id === auth.user?.id)
  return (me?.role || getDefaultFamilyRole()) as FamilyRole
})
const canManage = computed(() => getFamilyRoleDef(myRole.value).CanManage())
const assignableRoles = getAssignableFamilyRoles()

onMounted(async () => {
  pageLoading.value = true
  await Promise.all([loadMembers(), loadRequests()])
  pageLoading.value = false
})

async function loadMembers() {
  try {
    members.value = await api.get<FamilyMember[]>('/members')
  } catch { members.value = [] }
}

async function loadRequests() {
  try {
    requests.value = await api.get<FamilyMember[]>('/family/join-requests')
  } catch { requests.value = [] }
}

async function changeRole(userId: string, role: FamilyRole) {
  loading.value[userId] = true
  clearError()
  try {
    await api.put('/members/' + userId + '/role', { role })
    await loadMembers()
  } catch (e: any) { setError(e) }
  finally { loading.value[userId] = false }
}

async function removeMember(userId: string) {
  if (!await useConfirm(t('members.removeConfirm'))) return
  loading.value[userId] = true
  clearError()
  try {
    await api.delete('/members/' + userId)
    await loadMembers()
  } catch (e: any) { setError(e) }
  finally { loading.value[userId] = false }
}

async function reviewRequest(userId: string, action: 'active' | 'rejected') {
  loading.value[userId] = true
  clearError()
  try {
    await api.put('/family/join-requests', { user_id: userId, action })
    await Promise.all([loadMembers(), loadRequests()])
    if (activeTab.value === 'requests' && requests.value.length === 0) {
      activeTab.value = 'members'
    }
  } catch (e: any) { setError(e) }
  finally { loading.value[userId] = false }
}

</script>

<template>
  <PageContainer>
    <PageHeader :title="t('members.heading')" />

    <ErrorDisplay :error="error" @close="clearError" />

    <LoadingSpinner :text="t('app.loading')" v-if="pageLoading" />
    <template v-else>

    <!-- Tabs -->
    <div class="tabs">
      <button
        class="tab" :class="{ active: activeTab === 'members' }"
        @click="activeTab = 'members'"
      >
        {{ t('members.tabMembers') }}
      </button>
      <button
        v-if="canManage"
        class="tab relative" :class="{ active: activeTab === 'requests' }"
        @click="activeTab = 'requests'"
      >
        {{ t('members.tabRequests') }}
        <span v-if="requests.length" class="ml-1.5 px-1.5 py-0.5 rounded-full bg-danger text-white text-xs">{{ requests.length }}</span>
      </button>
    </div>

    <!-- Members Tab -->
    <div v-if="activeTab === 'members'">
      <div v-if="members.length === 0" class="empty-state">{{ t('members.empty') }}</div>
      <div v-for="m in members" :key="m.id" class="card mb-2 flex items-center justify-between gap-3">
        <div class="flex items-center gap-3 min-w-0">
          <div class="w-9 h-9 rounded-full bg-primary/20 flex items-center justify-center text-primary font-bold text-sm flex-shrink-0">
            {{ (m.user?.display_name || m.user_id)[0]?.toUpperCase() }}
          </div>
          <div class="min-w-0">
            <p class="font-medium dark:text-gray-200 truncate">{{ m.user?.display_name || m.user_id }}</p>
            <p class="text-xs text-gray-400 truncate">{{ m.user?.email }}</p>
          </div>
        </div>
        <div class="flex items-center gap-2 flex-shrink-0">
          <!-- Role badge / selector -->
          <template v-if="canManage && !getFamilyRoleDef(m.role).IsOwner()">
            <select
              :value="m.role"
              :disabled="loading[m.user_id]"
              class="input w-auto text-xs py-1 px-2"
              @change="changeRole(m.user_id, ($event.target as HTMLSelectElement).value as FamilyRole)"
            >
              <option v-for="r in assignableRoles" :key="r.Role()" :value="r.Role()">{{ t(r.LabelKey()) }}</option>
            </select>
          </template>
          <span v-else class="text-xs px-2 py-1 rounded-full" :class="getFamilyRoleDef(m.role).BadgeClass()">{{ t(getFamilyRoleDef(m.role).LabelKey()) }}</span>

          <!-- Remove button (not for owner) -->
          <button
            v-if="canManage && !getFamilyRoleDef(m.role).IsOwner() && m.user_id !== auth.user?.id"
            :disabled="loading[m.user_id]"
            class="btn-ghost text-xs text-danger"
            @click="removeMember(m.user_id)"
          >{{ t('members.remove') }}</button>
        </div>
      </div>
    </div>

    <!-- Requests Tab -->
    <div v-if="activeTab === 'requests'">
      <div v-if="requests.length === 0" class="text-center text-gray-400 py-8">{{ t('members.emptyRequests') }}</div>
      <div v-for="r in requests" :key="r.id" class="card mb-2 flex items-center justify-between gap-3">
        <div class="flex items-center gap-3 min-w-0">
          <div class="w-9 h-9 rounded-full bg-gray-200 dark:bg-gray-700 flex items-center justify-center text-gray-500 font-bold text-sm flex-shrink-0">
            {{ (r.user?.display_name || r.user_id)[0]?.toUpperCase() }}
          </div>
          <div class="min-w-0">
            <p class="font-medium dark:text-gray-200 truncate">{{ r.user?.display_name || r.user_id }}</p>
            <p class="text-xs text-gray-400 truncate">{{ r.user?.email }}</p>
          </div>
        </div>
        <div class="flex items-center gap-2 flex-shrink-0">
          <button
            :disabled="loading[r.user_id]"
            class="text-xs px-3 py-1.5 rounded-lg bg-green-100 dark:bg-green-900 text-green-700 dark:text-green-300 hover:bg-green-200 dark:hover:bg-green-800 transition-colors"
            @click="reviewRequest(r.user_id, 'active')"
          >{{ t('members.approve') }}</button>
          <button
            :disabled="loading[r.user_id]"
            class="text-xs px-3 py-1.5 rounded-lg bg-red-100 dark:bg-red-900 text-red-700 dark:text-red-300 hover:bg-red-200 dark:hover:bg-red-800 transition-colors"
            @click="reviewRequest(r.user_id, 'rejected')"
          >{{ t('members.reject') }}</button>
        </div>
      </div>
    </div>
    </template>
  </PageContainer>
</template>
