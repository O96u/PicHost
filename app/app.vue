<script setup lang="ts">
const { t, setLocale, locale } = useI18n()
const colorMode = useColorMode()
const { branding, refreshBranding } = useSiteBranding()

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

async function applyDefaults() {
  if (!hasAppearanceOverride('locale') && branding.value.defaultLocale !== 'browser' && locale.value !== branding.value.defaultLocale) {
    await setLocale(branding.value.defaultLocale)
  }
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
})
watch(() => [branding.value.defaultLocale, branding.value.defaultTheme], () => {
  void applyDefaults()
})
</script>

<template>
  <UApp>
    <NuxtPage />
  </UApp>
</template>
