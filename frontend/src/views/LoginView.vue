<script setup lang="ts">
import { ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from '@/i18n'
import { useAuthStore } from '@/stores/auth'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import PageContainer from '@/components/PageContainer.vue'
import { useErrorHandler } from '@/composables/useErrorHandler'

const { t } = useI18n()
const route = useRoute()
const auth = useAuthStore()

const username = ref('')
const password = ref('')
const submitting = ref(false)
const { error, setError, clearError } = useErrorHandler()

const redirect = (() => {
  const q = route.query.redirect as string
  if (q && q !== '/login' && q !== '/register') return q
  return '/'
})()

async function handleLogin() {
  if (submitting.value) return
  clearError()
  submitting.value = true
  try {
    await auth.login(username.value, password.value)
    window.location.href = redirect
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
      <h1 class="text-2xl font-bold text-center mb-6 dark:text-gray-200">{{ t('login.heading') }}</h1>
      <form @submit.prevent="handleLogin" class="flex flex-col gap-3">
        <input
          v-model="username"
          data-testid="login-username"
          class="input"
          :placeholder="t('login.usernamePlaceholder')"
          autocomplete="username"
          required
        />
        <input
          v-model="password"
          data-testid="login-password"
          type="password"
          class="input"
          :placeholder="t('login.passwordPlaceholder')"
          autocomplete="current-password"
          required
        />
        <ErrorDisplay :error="error" @close="clearError" />
        <button type="submit" data-testid="login-submit" class="btn-primary w-full mt-2" :disabled="submitting">
          {{ submitting ? t('app.submitting') : t('login.submit') }}
        </button>
      </form>
      <p class="text-center text-sm text-gray-400 dark:text-gray-500 mt-4">
        {{ t('login.noAccount') }}<router-link to="/register" class="text-primary hover:underline ml-1">{{ t('login.toRegister') }}</router-link>
      </p>
    </div>
  </div>
  </PageContainer>
</template>
