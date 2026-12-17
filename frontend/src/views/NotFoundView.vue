<script setup lang="ts">
import { useI18n } from '@/i18n'
import PageContainer from '@/components/PageContainer.vue'
const { t } = useI18n()
</script>

<template>
  <PageContainer fluid>
  <div class="min-h-full flex flex-col items-center justify-center gap-3 p-4">
    <h1 class="text-6xl font-bold text-gray-300 dark:text-gray-600">{{ t('notFound.code') }}</h1>
    <p class="text-lg dark:text-gray-400">{{ t('notFound.message') }}</p>
    <router-link to="/" class="text-primary hover:underline">{{ t('notFound.backHome') }}</router-link>
  </div>
  </PageContainer>
</template>
