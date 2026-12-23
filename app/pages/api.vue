<script setup lang="ts">
interface UserTokenResponse {
  tokenPrefix?: string
  tokenScope?: 'upload' | 'manage'
  hasToken: boolean
  recoverable?: boolean
  env: {
    webpQuality: number
    refererConfigured: boolean
    siteBaseUrl: string
    imageBaseUrl: string
    appVersion: string
  }
}

const { isChecking, isAuthenticated, sessionRevision, checkSession, handleAuthError, fetchStatus } = useAuth()
const toast = useToast()
const { t, locale } = useI18n()

const tokenSettings = ref<UserTokenResponse | null>(null)
const loading = ref(false)
const regenerating = ref(false)
const changingToken = ref(false)
const confirmRegenerateOpen = ref(false)
const regenerateResultOpen = ref(false)
const newToken = ref('')
const revealOpen = ref(false)
const revealing = ref(false)
const revealPassword = ref('')
const revealError = ref('')
const resultIsReveal = ref(false)
let secretEpoch = 0
let hideTimer: ReturnType<typeof setTimeout> | undefined

function clearToken() {
  secretEpoch++
  clearTimeout(hideTimer)
  newToken.value = ''
  revealPassword.value = ''
  revealError.value = ''
  revealOpen.value = false
  regenerateResultOpen.value = false
  revealing.value = false
}

function showResult(value: string, revealed: boolean) {
  clearTimeout(hideTimer)
  newToken.value = value
  resultIsReveal.value = revealed
  regenerateResultOpen.value = true
  hideTimer = setTimeout(clearToken, 60000)
}

function requestReveal() {
  if (!tokenSettings.value?.recoverable || loading.value || regenerating.value) return
  clearToken()
  revealOpen.value = true
}

function setRevealOpen(open: boolean) {
  if (!open) clearToken()
  else revealOpen.value = true
}

async function revealToken() {
  if (revealing.value || !revealPassword.value) return
  const epoch = secretEpoch
  const revision = sessionRevision.value
  const password = revealPassword.value
  revealPassword.value = ''
  revealError.value = ''
  revealing.value = true
  try {
    const response = await $fetch<{ apiUploadToken: string }>('/api/user/api-token/reveal', {
      method: 'POST',
      credentials: 'include',
      body: { password }
    })
    if (epoch !== secretEpoch || revision !== sessionRevision.value || !isAuthenticated.value) return
    revealOpen.value = false
    showResult(response.apiUploadToken, true)
  } catch (error: unknown) {
    if (epoch !== secretEpoch || revision !== sessionRevision.value) return
    const status = typeof error === 'object' && error !== null && 'statusCode' in error ? error.statusCode : undefined
    if (status === 401) handleAuthError(error)
    else if (status === 403) revealError.value = t('api.revealWrongPassword')
    else if (status === 429) revealError.value = t('api.revealRateLimited')
    else if (status === 409 || status === 404) {
      revealError.value = t('api.revealUnavailable')
      await loadTokenSettings()
    } else revealError.value = t('api.revealFailed')
  } finally {
    if (epoch === secretEpoch) revealing.value = false
  }
}
const tokenScope = ref<'upload' | 'manage'>('upload')
const scopeOptions = computed(() => [
  { label: locale.value === 'zh-CN' ? '仅上传' : 'Upload only', value: 'upload' as const },
  { label: locale.value === 'zh-CN' ? '上传及管理自己的图片' : 'Upload and manage own images', value: 'manage' as const }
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

const canRegenerate = computed(() => !loading.value && !regenerating.value && !changingToken.value)

const authHeader = 'YOUR-TOKEN'

const imageBaseUrl = computed(() => {
  const configured = tokenSettings.value?.env.imageBaseUrl
  if (configured) return configured
  return baseUrl.value
})

const apiDocs = computed(() =>
  buildApiDocs({
    baseUrl: baseUrl.value,
    imageBaseUrl: imageBaseUrl.value,
    authHeader
  })
)

const activeEndpoint = computed(() =>
  apiDocs.value.find(endpoint => endpoint.id === activeEndpointId.value) ?? apiDocs.value[0]
)

async function revokeToken() {
  if (changingToken.value || loading.value || regenerating.value) return
  if (!window.confirm(locale.value === 'zh-CN' ? '撤销 Token？现有客户端将无法继续调用。' : 'Revoke the token? Existing clients will stop working.')) return
  changingToken.value = true
  try {
    await $fetch('/api/user/api-token' as string, { method: 'DELETE' })
    clearToken()
    await loadTokenSettings()
  } catch {
    toast.add({ title: t('api.regenerateFailed'), color: 'error' })
  } finally {
    changingToken.value = false
  }
}

async function changeScope(scope: 'upload' | 'manage') {
  if (changingToken.value || loading.value || regenerating.value || tokenSettings.value?.tokenScope === scope) return
  changingToken.value = true
  try {
    await $fetch('/api/user/api-token' as string, { method: 'PATCH', body: { scope } })
    await loadTokenSettings()
  } catch {
    toast.add({ title: t('api.regenerateFailed'), color: 'error' })
  } finally {
    changingToken.value = false
  }
}

async function loadTokenSettings() {
  loading.value = true
  const revision = sessionRevision.value
  try {
    const response = await $fetch<UserTokenResponse>('/api/user/api-token', {
      credentials: 'include'
    })
    if (revision === sessionRevision.value && isAuthenticated.value) tokenSettings.value = response
  } catch (error: unknown) {
    if (revision !== sessionRevision.value) return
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
  clearToken()
  const epoch = secretEpoch
  const revision = sessionRevision.value
  regenerating.value = true
  try {
    const response = await $fetch<{ apiUploadToken: string }>(
      '/api/user/api-token/regenerate',
      { method: 'POST', credentials: 'include', body: { scope: tokenScope.value } }
    )
    if (epoch !== secretEpoch || revision !== sessionRevision.value || !isAuthenticated.value) return
    showResult(response.apiUploadToken, false)
    await loadTokenSettings()
  } catch (error: unknown) {
    if (epoch !== secretEpoch || revision !== sessionRevision.value) return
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
  clearToken()
}

function setResultOpen(open: boolean) {
  if (!open) clearToken()
}

watch(sessionRevision, () => {
  clearToken()
  confirmRegenerateOpen.value = false
  tokenSettings.value = null
  if (isAuthenticated.value) void loadTokenSettings()
})
onScopeDispose(clearToken)

onMounted(async () => {
  const status = await fetchStatus()
  if (!status.initialized) {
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
    clearToken()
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
              :recoverable="tokenSettings?.recoverable"
              :configured="tokenSettings?.hasToken"
              :token-prefix="tokenSettings?.tokenPrefix"
              :loading="loading || changingToken"
              :regenerating="regenerating"
              :can-regenerate="canRegenerate"
              @regenerate="requestRegenerate"
              @reveal="requestReveal"
            />

            <div v-if="tokenSettings?.hasToken" class="space-y-4 border-b border-default bg-default px-5 pb-5 sm:px-6">
              <div class="flex items-start gap-2 rounded-lg bg-elevated p-3 text-xs leading-relaxed text-muted">
                <UIcon name="i-lucide-shield-check" class="mt-0.5 size-4 shrink-0 text-primary" />
                {{ tokenSettings.recoverable ? t('api.recoverableHint') : t('api.legacyTokenHint') }}
              </div>
              <div>
                <h3 class="mb-2 text-sm font-medium text-highlighted">
                  {{ locale === 'zh-CN' ? 'Token 权限' : 'Token permissions' }}
                </h3>
                <div class="grid gap-2 sm:grid-cols-2" role="group" :aria-label="locale === 'zh-CN' ? 'Token 权限' : 'Token permissions'">
                  <button
                    v-for="option in scopeOptions"
                    :key="option.value"
                    type="button"
                    :aria-pressed="tokenSettings.tokenScope === option.value"
                    :disabled="loading || regenerating || changingToken"
                    class="flex cursor-pointer items-start gap-2 rounded-xl border p-3 text-left transition-colors disabled:cursor-not-allowed disabled:opacity-60"
                    :class="tokenSettings.tokenScope === option.value ? 'border-primary bg-primary/5' : 'border-default hover:bg-elevated'"
                    @click="changeScope(option.value)"
                  >
                    <UIcon :name="tokenSettings.tokenScope === option.value ? 'i-lucide-circle-check' : 'i-lucide-circle'" class="mt-0.5 size-4 shrink-0" :class="tokenSettings.tokenScope === option.value ? 'text-primary' : 'text-muted'" />
                    <span class="min-w-0">
                      <span class="block text-sm font-medium">{{ option.label }}</span>
                      <span class="mt-1 block text-xs leading-relaxed text-muted">{{ option.value === 'upload' ? (locale === 'zh-CN' ? '仅允许上传图片' : 'Upload images only') : (locale === 'zh-CN' ? '上传、查询和管理自己的图片' : 'Upload, query and manage own images') }}</span>
                    </span>
                  </button>
                </div>
              </div>
              <div class="flex flex-wrap items-center justify-between gap-3 border-t border-default pt-3">
                <span class="text-xs text-muted">{{ locale === 'zh-CN' ? '撤销后，现有 Token 将立即失效。' : 'Revoking immediately invalidates the existing token.' }}</span>
                <UButton size="sm" color="error" variant="outline" icon="i-lucide-shield-x" :disabled="loading || regenerating || changingToken" :label="locale === 'zh-CN' ? '撤销 Token' : 'Revoke token'" @click="revokeToken" />
              </div>
            </div>
            <ApiDocView
              v-if="activeEndpoint"
              :endpoint="activeEndpoint"
            />
          </div>

          <ApiDebugger
            v-if="activeEndpoint"
            :endpoint="activeEndpoint"
            token=""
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
      <template #body>
        <URadioGroup v-model="tokenScope" :items="scopeOptions" />
        <p class="mt-2 text-xs text-muted">
          {{ t('api.recoverableHint') }}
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
      :open="revealOpen"
      :title="t('api.revealTitle')"
      :description="t('api.revealDesc')"
      @update:open="setRevealOpen"
    >
      <template #body>
        <form
          class="space-y-3"
          @submit.prevent="revealToken"
        >
          <UFormField :label="t('api.revealPassword')">
            <UInput
              v-model="revealPassword"
              type="password"
              autocomplete="current-password"
              data-testid="token-reveal-password"
              class="w-full"
            />
          </UFormField>
          <p
            v-if="revealError"
            class="text-sm text-error"
            role="alert"
            data-testid="token-reveal-error"
          >
            {{ revealError }}
          </p>
          <div class="flex justify-end gap-2">
            <UButton
              :label="t('common.cancel')"
              variant="outline"
              color="neutral"
              @click="clearToken"
            />
            <UButton
              type="submit"
              :label="t('api.revealConfirm')"
              :disabled="!revealPassword"
              :loading="revealing"
              data-testid="token-reveal-submit"
            />
          </div>
        </form>
      </template>
    </UModal>

    <UModal
      :open="regenerateResultOpen"
      :title="resultIsReveal ? t('api.revealedTitle') : t('api.newTokenTitle')"
      :description="t('api.newTokenDesc')"
      @update:open="setResultOpen"
    >
      <template #body>
        <UInput
          :model-value="newToken"
          data-testid="token-revealed-value"
          readonly
          @focus="($event.target as HTMLInputElement).select()"
          class="w-full font-mono text-sm"
        />
      </template>
      <template #footer>
        <div class="flex w-full flex-wrap justify-end gap-2">
          <CopyButton
            :label="t('api.copyToken')"
            :value="newToken"
            data-testid="token-copy-confirm"
          />
          <UButton
            :label="t('api.saved')"
            data-testid="token-reveal-close"
            @click="closeRegenerateResult"
          />
        </div>
      </template>
    </UModal>
  </div>
</template>
