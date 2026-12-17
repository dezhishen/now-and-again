import { ref, computed, watchEffect } from 'vue'

type Theme = 'light' | 'dark' | 'auto'

const STORAGE_KEY = 'na_theme'
const stored = localStorage.getItem(STORAGE_KEY) as Theme | null
const theme = ref<Theme>(stored || 'auto')
const isDark = ref(false)

interface ThemeAction {
  ResolveDark(systemDark: boolean): boolean
  Label(): string
  Title(): string
}

const THEME_ACTIONS: Record<Theme, ThemeAction> = {
  light: { ResolveDark: () => false, Label: () => '☀️', Title: () => '浅色模式' },
  dark: { ResolveDark: () => true, Label: () => '🌙', Title: () => '深色模式' },
  auto: { ResolveDark: systemDark => systemDark, Label: () => '💻', Title: () => '跟随系统' },
}

function themeActionFor(value: Theme): ThemeAction {
  return THEME_ACTIONS[value] || THEME_ACTIONS.auto
}

function applyTheme() {
  const dark = themeActionFor(theme.value).ResolveDark(window.matchMedia('(prefers-color-scheme: dark)').matches)
  isDark.value = dark
  document.documentElement.classList.toggle('dark', dark)
}

applyTheme()
watchEffect(() => {
  localStorage.setItem(STORAGE_KEY, theme.value)
  applyTheme()
})

window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => applyTheme())

export function useDark() {
  const label = computed(() => themeActionFor(theme.value).Label())
  const title = computed(() => themeActionFor(theme.value).Title())

  function cycle() {
    const order: Theme[] = ['light', 'dark', 'auto']
    const idx = order.indexOf(theme.value)
    theme.value = order[(idx + 1) % order.length]
  }

  return { isDark, theme, cycle, label, title }
}
