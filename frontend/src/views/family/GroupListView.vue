<script setup lang="ts">
import {computed, inject, onMounted, ref, type Ref, watch} from 'vue'
import { useI18n } from '@/i18n'
import { useAuthStore } from '@/stores/auth'
import { api } from '@/api/client'
import LoadingSpinner from '@/components/LoadingSpinner.vue'
import { useLoading } from '@/composables/useLoading'
import { useConfirm } from '@/composables/useConfirm'
import { useErrorHandler } from '@/composables/useErrorHandler'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import PageHeader from '@/components/PageHeader.vue'
import PageContainer from '@/components/PageContainer.vue'
import NotificationEventSettingsModal from '@/components/NotificationEventSettingsModal.vue'
import { getFamilyRoleDef } from '@/composables/useFamilyRoles'
import type { FamilyGroup, FamilyGroupMember } from '@/types'

const { t } = useI18n()
const auth = useAuthStore()

// Reload data when this tab becomes active
const refreshKey = inject<Ref<string>>('refreshKey', ref(''))
watch(refreshKey, (newVal) => { if (newVal === 'groups') withLoading(loadGroups) })

const groups = ref<FamilyGroup[]>([])
const { loading: pageLoading, withLoading } = useLoading()
const showCreate = ref(false)
const notificationSettingsModalRef = ref<InstanceType<typeof NotificationEventSettingsModal> | null>(null)
const newName = ref('')
const newDesc = ref('')
const { error, setError, clearError } = useErrorHandler()
const loading = ref<Record<string, boolean>>({})

interface GroupDetail {
  members: FamilyGroupMember[]
  requests: FamilyGroupMember[]
}
const memberCache = ref<Record<string, FamilyGroupMember[]>>({})

// Member management modal
const manageGroupId = ref('')
const manageTab = ref<'members' | 'requests'>('members')
const manageDetail = ref<GroupDetail | null>(null)
const manageLoading = ref(false)
const isFamilyAdmin = ref(false)

// Delete group modal
const deleteTarget = ref<FamilyGroup | null>(null)
const transferGroupID = ref('')
const deleting = ref(false)
const deleteTransferTargets = computed(() =>
  groups.value.filter(g => g.id !== deleteTarget.value?.id),
)

onMounted(() => { withLoading(loadGroups) })

async function loadGroups() {
  try { groups.value = await api.get<FamilyGroup[]>('/groups') } catch { groups.value = [] }
  for (const g of groups.value) {
    try {
      memberCache.value[g.id] = await api.get<FamilyGroupMember[]>('/groups/' + g.id + '/members')
    } catch { memberCache.value[g.id] = [] }
  }
  // Check if current user is family owner/admin
  try {
    const members = await api.get<{ user_id: string; role: string }[]>('/members')
    const me = members.find(m => m.user_id === auth.user?.id)
    isFamilyAdmin.value = getFamilyRoleDef(me?.role).CanManage()
  } catch { /* */ }
}

async function createGroup() {
  clearError()
  try {
    await api.post('/groups', { name: newName.value, description: newDesc.value })
    newName.value = ''; newDesc.value = ''; showCreate.value = false
    await loadGroups()
  } catch (e: any) { setError(e) }
}

async function openManage(groupId: string) {
  manageGroupId.value = groupId
  manageTab.value = 'members'
  manageLoading.value = true
  try {
    const [members, requests] = await Promise.all([
      api.get<FamilyGroupMember[]>('/groups/' + groupId + '/members'),
      api.get<FamilyGroupMember[]>('/groups/' + groupId + '/join-requests').catch(() => [] as FamilyGroupMember[]),
    ])
    manageDetail.value = { members, requests }
  } catch {
    manageDetail.value = { members: [], requests: [] }
  }
  finally { manageLoading.value = false }
}

function isGroupOwner(): boolean {
  if (isFamilyAdmin.value) return true
  return manageDetail.value?.members.some(m => m.user_id === auth.user?.id && getFamilyRoleDef(m.role).IsOwner()) ?? false
}

function isMember(groupId: string): boolean {
  return memberCache.value[groupId]?.some(m => m.user_id === auth.user?.id) ?? false
}

function isGroupOwnerOf(groupId: string): boolean {
  return memberCache.value[groupId]?.some(m => m.user_id === auth.user?.id && getFamilyRoleDef(m.role).IsOwner()) ?? false
}

function isGroupAdmin(groupId: string): boolean {
  if (isFamilyAdmin.value) return true
  return memberCache.value[groupId]?.some(m => m.user_id === auth.user?.id && getFamilyRoleDef(m.role).IsOwner()) ?? false
}

async function joinGroup(groupId: string) {
  loading.value[groupId] = true
  try {
    await api.post('/groups/' + groupId + '/join')
    // Refresh member cache so buttons update
    memberCache.value[groupId] = await api.get<FamilyGroupMember[]>('/groups/' + groupId + '/members')
  } catch (e: any) { setError(e) }
  finally { loading.value[groupId] = false }
}

async function leaveGroup(groupId: string) {
  loading.value[groupId] = true
  try {
    await api.post('/groups/' + groupId + '/leave')
    memberCache.value[groupId] = await api.get<FamilyGroupMember[]>('/groups/' + groupId + '/members')
  } catch (e: any) { setError(e) }
  finally { loading.value[groupId] = false }
}

function openDeleteGroup(group: FamilyGroup) {
  transferGroupID.value = ''
  deleteTarget.value = group
}

function closeDeleteGroup() {
  if (deleting.value) return
  deleteTarget.value = null
  transferGroupID.value = ''
}

async function confirmDeleteGroup() {
  const group = deleteTarget.value
  if (!group || deleting.value) return
  deleting.value = true
  loading.value[group.id] = true
  try {
    let path = '/groups/' + group.id
    if (transferGroupID.value) {
      path += '?transfer_to_group_id=' + encodeURIComponent(transferGroupID.value)
    }
    await api.delete(path)
    groups.value = groups.value.filter(g => g.id !== group.id)
    delete memberCache.value[group.id]
    if (manageGroupId.value === group.id) {
      manageDetail.value = null
      manageGroupId.value = ''
    }
    deleteTarget.value = null
    transferGroupID.value = ''
  } catch (e: any) { setError(e) }
  finally {
    deleting.value = false
    loading.value[group.id] = false
  }
}

async function reviewRequest(userId: string, action: 'active' | 'rejected') {
  loading.value[userId] = true
  try {
    await api.put('/groups/' + manageGroupId.value + '/join-requests', { user_id: userId, action })
    await openManage(manageGroupId.value)
  } catch (e: any) { setError(e) }
  finally { loading.value[userId] = false }
}

async function removeMember(userId: string) {
  if (!await useConfirm(t('groups.removeConfirm'))) return
  loading.value[userId] = true
  try {
    await api.delete('/groups/' + manageGroupId.value + '/members/' + userId)
    await openManage(manageGroupId.value)
  } catch (e: any) { setError(e) }
  finally { loading.value[userId] = false }
}
</script>

<template>
  <PageContainer>
    <PageHeader :title="t('groups.heading')">
      <template #actions>
        <button class="btn-secondary text-sm" data-testid="notification-settings-btn-group" @click="notificationSettingsModalRef?.open()">🔔 {{ t('settingsPage.notificationConfigButton') }}</button>
        <button class="btn-primary text-sm" @click="showCreate = !showCreate">
          {{ showCreate ? t('groups.cancel') : '+ ' + t('groups.create') }}
        </button>
      </template>
    </PageHeader>

    <ErrorDisplay :error="error" @close="clearError" />

    <LoadingSpinner :text="t('app.loading')" v-if="pageLoading" />
    <template v-else>

    <!-- Create form -->
    <div v-if="showCreate" class="card mb-4 flex flex-col gap-2">
      <input v-model="newName" class="input" :placeholder="t('groups.name')" @keyup.enter="createGroup" />
      <input v-model="newDesc" class="input" :placeholder="t('groups.desc')" />
      <button class="btn-primary self-end" @click="createGroup">{{ t('groups.createBtn') }}</button>
    </div>

    <div v-if="groups.length === 0" class="empty-state">{{ t('groups.empty') }}</div>

    <!-- Group cards grid -->
    <div v-else class="grid grid-cols-[repeat(auto-fill,minmax(280px,1fr))] gap-3 items-start">
      <div v-for="g in groups" :key="g.id"
        class="card flex flex-col gap-1.5 hover:shadow-md transition-shadow h-full"
      >
        <!-- Header -->
        <div class="min-w-0">
          <p class="font-medium dark:text-gray-200 text-sm leading-snug truncate">{{ g.name }}</p>
          <p v-if="g.description" class="text-xs text-gray-400 truncate mt-0.5">{{ g.description }}</p>
        </div>

        <!-- Member avatars -->
        <div class="flex items-center -space-x-2">
          <template v-if="memberCache[g.id]?.length">
            <div v-for="(m, i) in memberCache[g.id].slice(0, 3)" :key="m.id"
              class="w-7 h-7 rounded-full bg-primary/20 flex items-center justify-center text-primary font-bold text-[10px] ring-2 ring-white dark:ring-gray-800 flex-shrink-0"
              :style="{ zIndex: 3 - i }"
            >
              {{ (m.user?.display_name || m.user_id)[0]?.toUpperCase() }}
            </div>
            <div v-if="memberCache[g.id].length > 3"
              class="w-7 h-7 rounded-full bg-gray-200 dark:bg-gray-600 flex items-center justify-center text-gray-400 dark:text-gray-300 font-bold text-[10px] ring-2 ring-white dark:ring-gray-800 flex-shrink-0"
            >+{{ memberCache[g.id].length - 3 }}</div>
          </template>
          <span v-else class="text-xs text-gray-400">-</span>
        </div>

        <!-- Actions -->
        <div class="flex gap-1.5 pt-1.5 border-t border-gray-100 dark:border-gray-700 mt-auto">
          <button v-if="!isMember(g.id)" class="flex-1 btn-primary text-xs" :disabled="loading[g.id]" @click="joinGroup(g.id)">{{ t('groups.join') }}</button>
          <button v-if="isMember(g.id) && !isGroupOwnerOf(g.id)" class="flex-1 btn-secondary text-xs" :disabled="loading[g.id]" @click="leaveGroup(g.id)">{{ t('groups.leave') }}</button>
          <button v-if="isGroupAdmin(g.id)" class="flex-1 btn-secondary text-xs" :disabled="loading[g.id]" @click="openManage(g.id)">{{ t('groups.manage') }}</button>
          <button v-if="isGroupAdmin(g.id)" class="btn-secondary text-xs text-danger" :disabled="loading[g.id]" @click="openDeleteGroup(g)">{{ t('groups.delete') }}</button>
        </div>
      </div>
    </div>

    </template>

    <NotificationEventSettingsModal
      ref="notificationSettingsModalRef"
      module-id="group"
      :events="['group_join_request', 'group_join_result']"
      title-key="settingsPage.groupNotificationTitle"
      hint-key="settingsPage.groupNotificationHint"
    />

    <!-- Member Management Modal -->
    <Teleport to="body">
      <div v-if="manageDetail" class="modal-overlay" v-esc="() => manageDetail = null">
        <div class="modal-panel max-w-lg p-0 overflow-hidden flex flex-col max-h-[80vh]">
          <div class="flex items-center justify-between px-4 py-3 border-b dark:border-gray-700">
            <h3 class="font-bold dark:text-gray-200">成员管理</h3>
            <button class="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300 text-lg" @click="manageDetail = null">✕</button>
          </div>

          <LoadingSpinner :text="t('app.loading')" v-if="manageLoading" />

          <template v-else>
            <!-- Tabs -->
            <div class="tabs-sm px-4 pt-3">
              <button
                class="tab-sm" :class="{ active: manageTab === 'members' }"
                @click="manageTab = 'members'"
              >成员 ({{ manageDetail.members.length }})</button>
              <button
                v-if="isGroupOwner()"
                class="tab-sm relative" :class="{ active: manageTab === 'requests' }"
                @click="manageTab = 'requests'"
              >
                待审核
                <span v-if="manageDetail.requests.length" class="ml-1 px-1 py-0.5 rounded-full bg-danger text-white text-[10px]">{{ manageDetail.requests.length }}</span>
              </button>
            </div>

            <!-- Members list -->
            <div class="flex-1 overflow-auto p-4">
              <div v-if="manageTab === 'members'">
                <div v-if="manageDetail.members.length === 0" class="text-sm text-gray-400 py-4 text-center">暂无成员</div>
                <div v-for="m in manageDetail.members" :key="m.id" class="flex items-center justify-between py-2">
                  <div class="flex items-center gap-2 min-w-0">
                    <div class="w-7 h-7 rounded-full bg-primary/20 flex items-center justify-center text-primary font-bold text-xs flex-shrink-0">
                      {{ (m.user?.display_name || m.user_id)[0]?.toUpperCase() }}
                    </div>
                    <span class="text-sm dark:text-gray-300 truncate">{{ m.user?.display_name || m.user_id }}</span>
                    <span class="text-xs px-1.5 py-0.5 rounded-full"
                      :class="getFamilyRoleDef(m.role).GroupBadgeClass()"
                    >{{ getFamilyRoleDef(m.role).GroupLabel() }}</span>
                  </div>
                  <button
                    v-if="isGroupOwner() && !getFamilyRoleDef(m.role).IsOwner()"
                    :disabled="loading[m.user_id]"
                    class="text-xs px-2 py-0.5 rounded text-danger hover:bg-red-50 dark:hover:bg-red-900/30 transition-colors"
                    @click="removeMember(m.user_id)"
                  >移除</button>
                </div>
              </div>

              <!-- Requests list -->
              <div v-if="manageTab === 'requests'">
                <div v-if="manageDetail.requests.length === 0" class="text-sm text-gray-400 py-4 text-center">没有待审核的申请</div>
                <div v-for="r in manageDetail.requests" :key="r.id" class="flex items-center justify-between py-2">
                  <div class="flex items-center gap-2 min-w-0">
                    <div class="w-7 h-7 rounded-full bg-gray-200 dark:bg-gray-700 flex items-center justify-center text-gray-500 font-bold text-xs flex-shrink-0">
                      {{ (r.user?.display_name || r.user_id)[0]?.toUpperCase() }}
                    </div>
                    <span class="text-sm dark:text-gray-300 truncate">{{ r.user?.display_name || r.user_id }}</span>
                  </div>
                  <div class="flex gap-1.5 flex-shrink-0">
                    <button :disabled="loading[r.user_id]" class="text-xs px-2 py-1 rounded bg-green-100 dark:bg-green-900 text-green-700 dark:text-green-300 hover:opacity-80" @click="reviewRequest(r.user_id, 'active')">通过</button>
                    <button :disabled="loading[r.user_id]" class="text-xs px-2 py-1 rounded bg-red-100 dark:bg-red-900 text-red-700 dark:text-red-300 hover:opacity-80" @click="reviewRequest(r.user_id, 'rejected')">拒绝</button>
                  </div>
                </div>
              </div>
            </div>
          </template>
        </div>
      </div>
    </Teleport>

    <!-- Delete Group Modal -->
    <Teleport to="body">
      <div v-if="deleteTarget" class="modal-overlay" v-esc="closeDeleteGroup">
        <div class="modal-panel max-w-md">
          <h4 class="modal-title mb-3">{{ t('groups.deleteTitle') }}</h4>
          <p class="text-sm text-gray-600 dark:text-gray-300">
            {{ t('groups.deleteConfirm', { name: deleteTarget.name }) }}
          </p>
          <p class="form-hint mt-2">{{ t('groups.deleteTransferHint') }}</p>
          <label class="form-label mt-4">{{ t('groups.deleteTransferLabel') }}</label>
          <select v-model="transferGroupID" class="input">
            <option value="">{{ t('groups.deleteTransferEmpty') }}</option>
            <option v-for="g in deleteTransferTargets" :key="g.id" :value="g.id">{{ g.name }}</option>
          </select>
          <div class="modal-footer">
            <button class="btn-secondary text-sm" :disabled="deleting" @click="closeDeleteGroup">{{ t('confirm.cancel') }}</button>
            <button class="btn-danger text-sm" :disabled="deleting" @click="confirmDeleteGroup">
              {{ deleting ? t('app.submitting') : t('groups.deleteAction') }}
            </button>
          </div>
        </div>
      </div>
    </Teleport>
  </PageContainer>
</template>
