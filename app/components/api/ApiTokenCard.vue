<script setup lang="ts">
const props = defineProps<{
  recoverable?: boolean
  configured?: boolean
  tokenPrefix?: string
  loading: boolean
  regenerating: boolean
  canRegenerate: boolean
}>()

const emit = defineEmits<{
  regenerate: []
  reveal: []
}>()

const { t } = useI18n()
const displayValue = computed(() => props.configured ? `${props.tokenPrefix || ''}…` : t('common.notConfigured'))
</script>

<template>
  <section class="bg-default">
    <div class="flex items-center gap-2 border-b border-default px-5 py-4 sm:px-6">
      <UIcon
        name="i-lucide-key-round"
        class="size-5 shrink-0 text-primary"
      />
      <h2 class="text-base font-semibold">
        {{ t('api.tokenTitle') }}
      </h2>
    </div>

    <div class="space-y-3 p-5 sm:p-6">
      <UAlert
        v-if="!configured && !loading"
        color="info"
        variant="subtle"
        icon="i-lucide-info"
        :title="t('api.notConfiguredTitle')"
        :description="t('api.notConfiguredDesc')"
      />

      <div class="flex flex-col gap-2 xl:flex-row xl:items-stretch">
        <UInput
          :model-value="displayValue"
          readonly
          class="min-w-0 flex-1 font-mono text-xs sm:text-sm"
          :loading="loading"
        />
        <div class="flex flex-wrap gap-2">
          <UButton
            size="sm"
            variant="outline"
            color="neutral"
            icon="i-lucide-eye"
            :label="t('api.showToken')"
            :disabled="!recoverable || loading"
            data-testid="token-reveal-open"
            @click="emit('reveal')"
          />
          <UButton
            size="sm"
            variant="outline"
            color="neutral"
            icon="i-lucide-copy"
            :label="t('common.copy')"
            :disabled="!recoverable || loading"
            data-testid="token-copy-open"
            @click="emit('reveal')"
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
        <template v-if="configured">
          · {{ t('api.tokenInvalidate') }}
        </template>
      </p>
    </div>
  </section>
</template>
