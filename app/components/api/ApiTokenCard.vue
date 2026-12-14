<script setup lang="ts">
const props = defineProps<{
  token: string
  configured?: boolean
  tokenPrefix?: string
  loading: boolean
  regenerating: boolean
  canRegenerate: boolean
}>()

const emit = defineEmits<{
  regenerate: []
}>()

const { t } = useI18n()
const toast = useToast()
const tokenVisible = ref(false)
const copying = ref(false)

function toggleTokenVisible() {
  tokenVisible.value = !tokenVisible.value
}

const displayValue = computed(() => {
  if (!props.token) return props.configured ? `${props.tokenPrefix || ''}…` : t('common.notConfigured')
  if (tokenVisible.value) return props.token
  return '•'.repeat(Math.min(props.token.length, 40))
})

async function copyToken() {
  if (!props.token || copying.value) return
  copying.value = true
  try {
    await navigator.clipboard.writeText(props.token)
    toast.add({ title: t('copy.copied'), color: 'success' })
  } catch {
    toast.add({ title: t('copy.failed'), color: 'error' })
  } finally {
    copying.value = false
  }
}
</script>

<template>
  <section class="border-b border-default">
    <div class="flex items-center gap-2 border-b border-default px-5 py-4 sm:px-6">
      <UIcon
        name="i-lucide-key-round"
        class="size-5 shrink-0 text-primary"
      />
      <h2 class="text-base font-semibold">
        {{ t('api.tokenTitle') }}
      </h2>
    </div>

    <div class="space-y-4 p-5 sm:p-6">
      <UAlert
        v-if="!token && !configured && !loading"
        color="info"
        variant="subtle"
        icon="i-lucide-info"
        :title="t('api.notConfiguredTitle')"
        :description="t('api.notConfiguredDesc')"
      />

      <div class="flex flex-col gap-2 sm:flex-row sm:items-stretch">
        <UInput
          :model-value="displayValue"
          readonly
          class="min-w-0 flex-1 font-mono text-xs sm:text-sm"
          :loading="loading"
        />
        <div class="flex gap-2">
          <UButton
            size="sm"
            variant="outline"
            color="neutral"
            :label="tokenVisible ? t('api.hideToken') : t('api.showToken')"
            :disabled="!token"
            @click="toggleTokenVisible"
          />
          <UButton
            size="sm"
            variant="outline"
            color="neutral"
            :label="t('common.copy')"
            :loading="copying"
            :disabled="!token"
            @click="copyToken"
          />
          <UButton
            icon="i-lucide-refresh-cw"
            :label="t('api.regenerate')"
            color="primary"
            variant="soft"
            size="sm"
            :loading="regenerating"
            :disabled="!canRegenerate"
            @click="emit('regenerate')"
          />
        </div>
      </div>

      <p
        class="text-xs text-muted"
      >
        {{ t('api.tokenHeader') }}
        <code class="font-mono">Auth-Token: &lt;token&gt;</code>
        <template v-if="token">
          · {{ t('api.tokenInvalidate') }}
        </template>
      </p>
    </div>
  </section>
</template>
