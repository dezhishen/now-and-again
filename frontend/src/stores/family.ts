import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { api } from '@/api/client'
import { isValidTimezone } from '@/composables/timezone'
import type { Family } from '@/types'

/**
 * Active family cache. Avoids each view re-fetching /families/:id just to read
 * timezone or family metadata.
 */
export const useFamilyStore = defineStore('family', () => {
  const activeFamily = ref<Family | null>(null)
  const loading = ref(false)
  let loadedId = ''

  async function ensureActiveFamily(familyId: string | null | undefined, force = false): Promise<Family | null> {
    if (!familyId) {
      activeFamily.value = null
      loadedId = ''
      return null
    }
    if (!force && loadedId === familyId && activeFamily.value) {
      return activeFamily.value
    }
    loading.value = true
    try {
      const fam = await api.get<Family>('/families/' + familyId)
      activeFamily.value = fam
      loadedId = familyId
      return fam
    } catch {
      if (loadedId === familyId) {
        activeFamily.value = null
        loadedId = ''
      }
      return activeFamily.value
    } finally {
      loading.value = false
    }
  }

  function setFamily(family: Family) {
    activeFamily.value = family
    loadedId = family.id
  }

  function clear() {
    activeFamily.value = null
    loadedId = ''
  }

  const timezone = computed(() => {
    const tz = activeFamily.value?.timezone
    return tz && isValidTimezone(tz) ? tz : 'Asia/Shanghai'
  })

  return { activeFamily, loading, timezone, ensureActiveFamily, setFamily, clear }
})
