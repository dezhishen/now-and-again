<script setup lang="ts">
import { ref, reactive } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from '@/i18n'
import { useAuthStore } from '@/stores/auth'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import PageContainer from '@/components/PageContainer.vue'
import { useErrorHandler } from '@/composables/useErrorHandler'

const { t } = useI18n()
const router = useRouter()
const auth = useAuthStore()
const form = reactive({ username: '', email: '', password: '', display_name: '' })
const submitting = ref(false)
const { error, setError, clearError } = useErrorHandler()

async function handleRegister() {
  if (submitting.value) return
  clearError()
  submitting.value = true
  try {
    await auth.register({ ...form })
    router.push('/login')
  } catch (e: any) {
    setError(e)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <PageContainer fluid>
  <div class="min-h-full flex items-center justify-center p-4">
    <div class="card w-full max-w-md">
      <h1 class="text-2xl font-bold text-center mb-6 dark:text-gray-200">{{ t('register.heading') }}</h1>
      <form @submit.prevent="handleRegister" class="flex flex-col gap-3">
        <input v-model="form.display_name" class="input" :placeholder="t('register.displayNamePlaceholder')" required />
        <input v-model="form.username" class="input" :placeholder="t('register.usernamePlaceholder')" required minlength="3" autocomplete="username" />
        <input v-model="form.email" type="email" class="input" :placeholder="t('register.emailPlaceholder')" required />
        <input v-model="form.password" type="password" class="input" :placeholder="t('register.passwordPlaceholder')" required minlength="8" autocomplete="new-password" />
        <ErrorDisplay :error="error" @close="clearError" />
        <button type="submit" class="btn-primary w-full mt-2" :disabled="submitting">{{ submitting ? t('app.submitting') : t('register.submit') }}</button>
      </form>
      <p class="text-center text-sm text-gray-400 dark:text-gray-500 mt-4">
        {{ t('register.hasAccount') }}<router-link to="/login" class="text-primary hover:underline ml-1">{{ t('register.toLogin') }}</router-link>
      </p>
    </div>
  </div>
  </PageContainer>
</template>
