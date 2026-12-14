<script setup lang="ts">
interface UserTokenResponse {
  apiUploadToken: string
  tokenPrefix?: string
  tokenScope?: 'upload' | 'manage'
  hasToken?: boolean
  tokenSource: 'env' | 'db' | 'none'
  envTokenOverride: boolean
  env: {
    webpQuality: number
    refererConfigured: boolean
    siteBaseUrl: string
    imageBaseUrl: string
    appVersion: string
  }
}

const { isChecking, isAuthenticated, checkSession, handleAuthError, fetchStatus, isAdmin } = useAuth()
const toast = useToast()
const { t, locale } = useI18n()

const tokenSettings = ref<UserTokenResponse | null>(null)
const loading = ref(false)
const regenerating = ref(false)
const confirmRegenerateOpen = ref(false)
const regenerateResultOpen = ref(false)
const newToken = ref('')
const tokenScope = ref<'upload' | 'manage'>('upload')
const goTokenMode = computed(() => tokenSettings.value?.hasToken !== undefined)
const scopeOptions = computed(() => [
  { label: locale.value === 'zh-CN' ? '仅上传' : 'Upload only', value: 'upload' },
  { label: locale.value === 'zh-CN' ? '上传及管理自己的图片' : 'Upload and manage own images', value: 'manage' }
])
const activeEndpointId = ref('upload')

const baseUrl = computed(() => {
  const configured = tokenSettings.value?.env.siteBaseUrl
  if (configured) return configured
  if (import.meta.client) {
    return window.location.origin
  }
  return tokenSettings.value?.env.imageBaseUrl ?? ''
})

const tokenDisplay = computed(() => newToken.value || tokenSettings.value?.apiUploadToken || '')
const hasToken = computed(() => tokenDisplay.value.length > 0)
const canRegenerate = computed(() => !loading.value)

const authHeader = computed(() =>
  hasToken.value ? tokenDisplay.value : 'YOUR-TOKEN'
)

const apiDocs = computed(() =>
  buildApiDocs({
    baseUrl: baseUrl.value,
    authHeader: authHeader.value
  })
)

const activeEndpoint = computed(() =>
  apiDocs.value.find(endpoint => endpoint.id === activeEndpointId.value) ?? apiDocs.value[0]
)

async function loadTokenSettings() {
  loading.value = true
  try {
    tokenSettings.value = await $fetch<UserTokenResponse>('/api/user/api-token', {
      credentials: 'include'
    })
  } catch (error: unknown) {
    handleAuthError(error)
    if (isAuthenticated.value) {
      toast.add({ title: t('api.loadFailed'), color: 'error' })
    }
    tokenSettings.value = null
  } finally {
    loading.value = false
  }
}

function requestRegenerate() {
  if (!canRegenerate.value) return
  confirmRegenerateOpen.value = true
}

async function confirmRegenerate() {
  confirmRegenerateOpen.value = false
  regenerating.value = true
  try {
    const response = await $fetch<{ apiUploadToken: string }>(
      '/api/user/api-token/regenerate',
      { method: 'POST', credentials: 'include', ...(goTokenMode.value ? { body: { scope: tokenScope.value } } : {}) }
    )
    newToken.value = response.apiUploadToken
    regenerateResultOpen.value = true
    await loadTokenSettings()
  } catch (error: unknown) {
    handleAuthError(error)
    if (isAuthenticated.value) {
      toast.add({ title: t('api.regenerateFailed'), color: 'error' })
    }
  } finally {
    regenerating.value = false
  }
}

function closeConfirmRegenerate() {
  confirmRegenerateOpen.value = false
}

function closeRegenerateResult() {
  regenerateResultOpen.value = false
}

onMounted(async () => {
  const status = await fetchStatus()
  if (!status.initialized && !status.legacyMode) {
    await navigateTo('/setup')
    return
  }
  await checkSession()
  if (isAuthenticated.value) {
    await loadTokenSettings()
  }
})

watch(isAuthenticated, async (authed, prev) => {
  if (authed && prev === false) {
    await nextTick()
    await loadTokenSettings()
  } else {
    tokenSettings.value = null
    newToken.value = ''
  }
})
</script>

<template>
  <div class="min-h-screen">
    <div
      v-if="isChecking"
      class="flex min-h-screen items-center justify-center"
    >
      <div class="flex flex-col items-center gap-3 text-muted">
        <UIcon
          name="i-lucide-loader-circle"
          class="size-8 animate-spin"
        />
        <p class="text-sm">
          {{ t('common.loadingSession') }}
        </p>
      </div>
    </div>

    <AdminLoginGate v-else-if="!isAuthenticated" />

    <AppShell v-else>
      <section class="overflow-hidden rounded-2xl border border-default bg-elevated shadow-sm">
        <div class="flex flex-col lg:flex-row lg:items-stretch">
          <ApiSidebar
            :endpoints="apiDocs"
            :active-id="activeEndpointId"
            @select="activeEndpointId = $event"
          />

          <div class="flex min-w-0 flex-1 flex-col bg-default lg:border-r lg:border-default">
            <ApiTokenCard
              :token="tokenDisplay"
              :loading="loading"
              :regenerating="regenerating"
              :can-regenerate="canRegenerate"
              token-source="db"
              :is-admin="isAdmin"
              @regenerate="requestRegenerate"
            />

            <p v-if="goTokenMode && tokenSettings?.hasToken && !tokenDisplay" class="px-4 py-2 text-xs text-muted">
              {{ locale === 'zh-CN' ? '令牌已配置，仅创建时显示完整值。' : 'Token configured; the full value is shown only at creation.' }} {{ tokenSettings.tokenPrefix }}…
            </p>

            <ApiDocView
              v-if="activeEndpoint"
              :endpoint="activeEndpoint"
            />
          </div>

          <ApiDebugger
            v-if="activeEndpoint"
            :endpoint="activeEndpoint"
            :token="tokenDisplay"
          />
        </div>
      </section>
    </AppShell>

    <UModal
      :open="confirmRegenerateOpen"
      :title="t('api.confirmRegenerateTitle')"
      :description="t('api.confirmRegenerateDesc')"
      @update:open="confirmRegenerateOpen = $event"
    >
      <template v-if="goTokenMode" #body>
        <URadioGroup v-model="tokenScope" :items="scopeOptions" />
        <p class="mt-2 text-xs text-muted">
          {{ locale === 'zh-CN' ? '完整令牌只在创建时返回，请妥善保存。' : 'Save the full token when it is created; it cannot be retrieved later.' }}
        </p>
      </template>
      <template #footer>
        <div class="flex justify-end gap-2">
          <UButton
            :label="t('common.cancel')"
            color="neutral"
            variant="outline"
            @click="closeConfirmRegenerate"
          />
          <UButton
            :label="t('api.confirmRegenerate')"
            color="warning"
            :loading="regenerating"
            @click="confirmRegenerate"
          />
        </div>
      </template>
    </UModal>

    <UModal
      :open="regenerateResultOpen"
      :title="t('api.newTokenTitle')"
      :description="t('api.newTokenDesc')"
      @update:open="regenerateResultOpen = $event"
    >
      <template #body>
        <UInput
          :model-value="newToken"
          readonly
          class="w-full font-mono text-sm"
        />
      </template>
      <template #footer>
        <div class="flex w-full flex-wrap justify-end gap-2">
          <CopyButton
            :label="t('api.copyToken')"
            :value="newToken"
          />
          <UButton
            :label="t('api.saved')"
            @click="closeRegenerateResult"
          />
        </div>
      </template>
    </UModal>
  </div>
</template>
