<script setup lang="ts">
import {markRaw, onMounted, provide, ref, watch} from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from '@/i18n'
import type { I18nKey } from '@/i18n'
import { useAuthStore } from '@/stores/auth'
import { useConfirm } from '@/composables/useConfirm'
import { useErrorHandler } from '@/composables/useErrorHandler'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import { getFamilyRoleDef } from '@/composables/useFamilyRoles'
import { api } from '@/api/client'

import DashboardView from './family/DashboardView.vue'
import GroupListView from './family/GroupListView.vue'
import MemberListView from './family/MemberListView.vue'
import FloorPlanView from './family/FloorPlanView.vue'
import LocationManageView from './family/LocationManageView.vue'
import TaskView from './family/TaskView.vue'
import IcsView from './family/IcsView.vue'
import SettingsView from './family/SettingsView.vue'
import TaskTemplateListView from './family/TaskTemplateListView.vue'

const { t } = useI18n()
const { error, setError, clearError } = useErrorHandler()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const showMenu = ref(false)
const isFamilyAdmin = ref(false)


interface Tab {
  id: string
  labelKey: I18nKey
  icon: string
  component: any
}

const NAV_ITEMS: { id: string; icon: string; labelKey: I18nKey; component: any; adminOnly?: boolean }[] = [
  { id: 'dashboard', icon: '🏠', labelKey: 'nav.dashboard', component: markRaw(DashboardView) },
  { id: 'tasks', icon: '✅', labelKey: 'nav.tasks', component: markRaw(TaskView) },
  { id: 'templates', icon: '📋', labelKey: 'nav.templates', component: markRaw(TaskTemplateListView) },
  { id: 'groups', icon: '👥', labelKey: 'nav.groups', component: markRaw(GroupListView) },
  { id: 'locations', icon: '📍', labelKey: 'nav.locations', component: markRaw(LocationManageView) },
  { id: 'members', icon: '👤', labelKey: 'nav.members', component: markRaw(MemberListView) },
  { id: 'floor-plan', icon: '🏠', labelKey: 'nav.floorPlan', component: markRaw(FloorPlanView) },
  { id: 'ics', icon: '📅', labelKey: 'nav.ics', component: markRaw(IcsView) },
  { id: 'settings', icon: '⚙️', labelKey: 'nav.settings', component: markRaw(SettingsView), adminOnly: true },
]

const tabs = ref<Tab[]>([])
const activeTabId = ref('')

// Provide the active tab ID so child components only reload when
// THEIR tab becomes active — not when any other tab switches.
const refreshKey = ref('')
provide('refreshKey', refreshKey)
provide('isFamilyAdmin', isFamilyAdmin)
watch(activeTabId, (newVal) => {
  if (newVal) refreshKey.value = newVal
})

function findNav(id: string) {
  return NAV_ITEMS.find(n => n.id === id)
}

function tabIdFromRouteName(routeName: unknown): string {
  const name = typeof routeName === 'string' ? routeName : ''
  if (!name.startsWith('family-')) return 'dashboard'
  const id = name.slice('family-'.length)
  return findNav(id) ? id : 'dashboard'
}

function ensureTab(id: string): Tab | undefined {
  const nav = findNav(id)
  if (!nav) return undefined
  const existing = tabs.value.find(t => t.id === id)
  if (existing) return existing
  const tab: Tab = { id: nav.id, labelKey: nav.labelKey, icon: nav.icon, component: nav.component }
  if (id === 'dashboard') {
    tabs.value.unshift(tab)
  } else {
    tabs.value.push(tab)
  }
  return tab
}

function syncRoute(id: string) {
  const targetName = `family-${id}`
  if (route.name !== targetName) {
    router.replace({ name: targetName })
  }
}

function activateTab(id: string, updateRoute = true) {
  const tab = ensureTab(id)
  if (!tab) return
  activeTabId.value = tab.id
  if (updateRoute) syncRoute(tab.id)
}

function openTab(id: string) {
  if (id === 'calendar') {
    window.open('/calendar', '_blank')
    return
  }
  activateTab(id)
}

function closeTab(id: string) {
  if (id === 'dashboard') return  // 首页不允许关闭
  const idx = tabs.value.findIndex(t => t.id === id)
  if (idx === -1) return
  tabs.value.splice(idx, 1)
  if (activeTabId.value === id) {
    const nextId = tabs.value[Math.min(idx, tabs.value.length - 1)]?.id || 'dashboard'
    activateTab(nextId)
  }
}

watch(() => route.name, (name) => {
  const tabId = tabIdFromRouteName(name)
  if (activeTabId.value !== tabId) {
    activateTab(tabId, false)
  }
})

onMounted(async () => {
  try {
    const members = await api.get<{ user_id: string; role: string }[]>('/members')
    const me = members.find(m => m.user_id === auth.user?.id)
    isFamilyAdmin.value = getFamilyRoleDef(me?.role).CanManage()
  } catch { /* */ }

  const initialTabId = tabIdFromRouteName(route.name)
  ensureTab('dashboard')
  activateTab(initialTabId, false)
  if (route.name !== `family-${initialTabId}`) {
    syncRoute(initialTabId)
  }
})

async function leaveFamily() {
  if (!await useConfirm(t('family.leaveConfirm'))) return
  try {
    await api.post('/family/leave')
    window.location.href = '/'
  } catch (e: any) { setError(e) }
}
</script>

<template>
  <div class="flex flex-col md:flex-row flex-1 min-h-0 min-w-0 overflow-hidden">
    <ErrorDisplay :error="error" @close="clearError" />
    <!-- Mobile hamburger -->
    <button class="md:hidden fixed top-2 left-3 z-40 w-8 h-8 rounded-lg flex items-center justify-center bg-gray-200 dark:bg-gray-700 shadow text-sm" @click="showMenu = !showMenu">
      {{ showMenu ? '✕' : '☰' }}
    </button>

    <!-- Sidebar -->
    <aside
      class="w-[200px] bg-white dark:bg-gray-800 border-r border-gray-200 dark:border-gray-700 p-4 flex-shrink-0 transition-transform overflow-y-auto"
      :class="showMenu ? 'fixed inset-y-0 left-0 z-30 translate-x-0' : 'max-md:fixed max-md:inset-y-0 max-md:left-0 max-md:z-30 max-md:-translate-x-full'"
      @click="showMenu = false"
    >
      <nav class="flex flex-col gap-1">
        <button
          v-for="nav in NAV_ITEMS.filter(n => !n.adminOnly || isFamilyAdmin)"
          :key="nav.id"
          :data-testid="'family-nav-' + nav.id"
          class="nav-item"
          :class="{ active: activeTabId === nav.id }"
          @click="openTab(nav.id)"
        >{{ nav.icon }} {{ t(nav.labelKey) }}</button>
        <hr class="my-2 border-gray-200 dark:border-gray-700" />
        <button class="px-3 py-2 rounded-lg text-left text-gray-400 hover:text-danger hover:bg-red-50 dark:hover:bg-red-900/20 transition-colors text-sm" @click="leaveFamily">🚪 {{ t('family.leaveFamily') }}</button>
      </nav>
    </aside>

    <!-- Overlay -->
    <div v-if="showMenu" class="md:hidden fixed inset-0 bg-black/30 z-20" @click="showMenu = false" />

    <!-- Content -->
    <main class="flex-1 flex flex-col pt-14 md:pt-0 min-w-0 min-h-0 overflow-hidden">
      <!-- Tab bar -->
      <div class="tab-bar">
        <button
          v-for="tab in tabs" :key="tab.id"
          class="tab group"
          :data-testid="'family-tab-' + tab.id"
          :class="{ active: activeTabId === tab.id }"
          @click="openTab(tab.id)"
        >
          <span class="truncate">{{ tab.icon }} {{ t(tab.labelKey) }}</span>
          <span class="ml-1 w-4 h-4 rounded-full flex items-center justify-center text-[10px] opacity-0 group-hover:opacity-100 hover:bg-gray-200 dark:hover:bg-gray-600 transition-opacity flex-shrink-0" v-if="tab.id !== 'dashboard'" @click.stop="closeTab(tab.id)">✕</span>
        </button>
      </div>

      <!-- Tab content: each page owns its own consistent scroll container -->
      <div class="flex-1 min-h-0 min-w-0 flex flex-col overflow-hidden">
        <component
          v-for="tab in tabs" :key="tab.id"
          :is="tab.component"
          v-show="activeTabId === tab.id"
        />
      </div>
    </main>
  </div>
</template>
