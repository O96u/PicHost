<script setup lang="ts">
const { t, setLocale, locale } = useI18n()
const colorMode = useColorMode()
const { branding, refreshBranding } = useSiteBranding()
const { pageResetKey, checkSession } = useAuth()
let checkingFocus = false
async function refreshSessionOnFocus() {
  if (document.visibilityState !== 'visible' || checkingFocus) return
  checkingFocus = true
  try {
    await checkSession()
  } finally {
    checkingFocus = false
  }
}
onMounted(() => {
  window.addEventListener('focus', refreshSessionOnFocus)
  document.addEventListener('visibilitychange', refreshSessionOnFocus)
})
onUnmounted(() => {
  window.removeEventListener('focus', refreshSessionOnFocus)
  document.removeEventListener('visibilitychange', refreshSessionOnFocus)
})

useHead(() => ({
  title: branding.value.siteName === 'PicHost' ? t('app.title') : branding.value.siteName,
  link: branding.value.faviconUrl
    ? [{ rel: 'icon', type: 'image/png', href: branding.value.faviconUrl }]
    : [
        { rel: 'icon', type: 'image/png', sizes: '64x64', href: '/favicon.png' },
        { rel: 'icon', type: 'image/png', sizes: '64x64', href: '/favicon-dark.png', media: '(prefers-color-scheme: dark)' }
      ],
  meta: [
    { name: 'description', content: branding.value.siteDescription || t('app.description') }
  ]
}))

const defaultsReady = ref(false)
let previousDefaultLocale: string | undefined

async function applyDefaults() {
  if (!hasAppearanceOverride('locale')) {
    const preferred = branding.value.defaultLocale
    if (preferred !== 'browser' && locale.value !== preferred) {
      await setLocale(preferred)
    } else if (preferred === 'browser' && previousDefaultLocale && previousDefaultLocale !== 'browser') {
      await setLocale(navigator.language.toLowerCase().startsWith('zh') ? 'zh-CN' : 'en')
    }
  }
  previousDefaultLocale = branding.value.defaultLocale
  if (!hasAppearanceOverride('theme')) colorMode.preference = branding.value.defaultTheme
}

onMounted(async () => {
  try {
    // Preserve a theme selected before this version introduced site defaults.
    if (!localStorage.getItem('pichost-appearance-theme') && ['light', 'dark'].includes(colorMode.preference)) {
      markAppearanceOverride('theme')
    } else if (!localStorage.getItem('pichost-appearance-theme')) {
      localStorage.setItem('pichost-appearance-theme', 'default')
    }
  } catch {
    // Storage may be unavailable in private browsing.
  }
  try {
    await refreshBranding()
  } catch {
    // The default brand is usable during initial setup or server downtime.
  }
  await applyDefaults()
  defaultsReady.value = true
})
watch(() => [branding.value.defaultLocale, branding.value.defaultTheme], () => {
  if (defaultsReady.value) void applyDefaults()
})
</script>

<template>
  <UApp>
    <NuxtPage :key="pageResetKey" />
  </UApp>
</template>
