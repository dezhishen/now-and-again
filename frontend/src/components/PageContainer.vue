<script setup lang="ts">
withDefaults(defineProps<{
  /** Fill available width without centered max-width/padding (full-bleed layouts). */
  fluid?: boolean
  /** Disable the container's own vertical scroll (page manages its own scroll). */
  noScroll?: boolean
}>(), {
  fluid: false,
  noScroll: false,
})
</script>

<template>
  <div class="page-scroll" :class="{ 'page-scroll-locked': noScroll }">
    <div :class="fluid ? 'page-content-fluid' : 'page-content'">
      <slot />
    </div>
  </div>
</template>
