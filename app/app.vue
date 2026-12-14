<script setup lang="ts">
const { t } = useI18n()

useHead({
  title: () => t('app.title'),
  link: [
    { rel: 'icon', type: 'image/png', sizes: '64x64', href: '/favicon.png' },
    { rel: 'icon', type: 'image/png', sizes: '64x64', href: '/favicon-dark.png', media: '(prefers-color-scheme: dark)' }
  ],
  meta: [
    { name: 'description', content: () => t('app.description') }
  ]
})
</script>

<template>
  <UApp>
    <NuxtPage />
  </UApp>
</template>
