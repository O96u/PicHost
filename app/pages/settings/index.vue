<script setup lang="ts">
import type { CdnRoute } from '~/types/cdn'
import type { SettingsTab } from '~/types/settings'
import { ADMIN_SETTINGS_TABS, USER_SETTINGS_TABS } from '~/types/settings'
import { willActivateDomainSeparation } from '~/utils/domain-separation'
import SettingsUploadPolicyFields from '~/components/settings/SettingsUploadPolicyFields.vue'

type SettingSource = 'env' | 'db' | 'none'
type WebpQualitySource = 'env' | 'db' | 'default'
type PolicySource = 'env' | 'db' | 'default'
type LoginVerificationMethod = 'slider' | 'turnstile' | 'cap' | 'none'
type MimeType = 'image/jpeg' | 'image/png' | 'image/webp' | 'image/gif' | 'image/svg+xml' | 'image/x-icon'

interface SettingsResponse {
  apiUploadToken: string
  webpQuality: number
  webpQualitySource: WebpQualitySource
  allowedRefererHosts: string
  refererSource: SettingSource
  refererEnvFallback: string
  imageBaseUrl: string
  imageBaseUrlConfigured: string
  imageBaseUrlSource: SettingSource
  effectiveImageBaseUrl: string
  siteBaseUrl: string
  siteBaseUrlConfigured: string
  siteBaseUrlSource: SettingSource
  effectiveSiteBaseUrl: string
  cdnRoutes: CdnRoute[]
  domainSeparation: boolean
  runtime: {
    currentOrigin: string
    currentHost: string
    hostRole: 'site' | 'image' | 'unknown' | 'single'
    trustedProxy?: boolean
    proxyPeer?: string
  }
  allowRegistration: boolean
  loginVerificationMethod: LoginVerificationMethod
  turnstileSiteKey: string
  turnstileSecretKey: string
  capApiEndpoint: string
  capSecret: string
  appVersion: string
  uploadMaxFileSizeMb: number
  uploadMaxFileSizeMbSource: PolicySource
  allowedMimeTypes: MimeType[]
  allowedMimeTypesSource: PolicySource
  uploadRateIpMax: number
  uploadRateIpMaxSource: PolicySource
  uploadRateTokenMax: number
  uploadRateTokenMaxSource: PolicySource
  uploadRateWindowMinutes: number
  uploadRateWindowMinutesSource: PolicySource
  loginRateMax: number
  loginRateMaxSource: PolicySource
  loginRateWindowMinutes: number
  loginRateWindowMinutesSource: PolicySource
  compressionMode: string
  deduplicateImages: boolean
  stripEXIF: boolean
  preserveOriginalUpload: boolean
  preserveOriginalUploadSource: PolicySource
  mimeTypeOptions: ReadonlyArray<{ mime: MimeType, label: string }>
}

const { isChecking, isAuthenticated, checkSession, handleAuthError, fetchStatus, isAdmin } = useAuth()
const toast = useToast()
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()

const allowedTabs = computed(() => (isAdmin.value ? ADMIN_SETTINGS_TABS : USER_SETTINGS_TABS))

const defaultTab = computed<SettingsTab>(() => (isAdmin.value ? 'basic' : 'tags'))

function parseTab(value: unknown): SettingsTab | null {
  if (typeof value !== 'string') return null
  return allowedTabs.value.includes(value as SettingsTab) ? value as SettingsTab : null
}

const activeTab = computed<SettingsTab>({
  get() {
    return parseTab(route.query.tab) ?? defaultTab.value
  },
  set(tab) {
    void router.replace({ query: { tab } })
  }
})

const sidebarItems = computed(() => {
  const labels: Record<SettingsTab, { label: string, icon: string }> = {
    users: { label: locale.value === 'zh-CN' ? '用户管理' : 'Users', icon: 'i-lucide-users' },
    maintenance: { label: locale.value === 'zh-CN' ? '数据维护' : 'Maintenance', icon: 'i-lucide-wrench' },
    upload: { label: locale.value === 'zh-CN' ? '上传与图片' : 'Upload & images', icon: 'i-lucide-image' },
    about: { label: locale.value === 'zh-CN' ? '关于 PicHost' : 'About PicHost', icon: 'i-lucide-info' },
    basic: { label: t('settings.navBasic'), icon: 'i-lucide-settings' },
    domains: { label: t('settings.navDomains'), icon: 'i-lucide-globe' },
    access: { label: t('settings.navAccess'), icon: 'i-lucide-shield' },
    random: { label: t('random.title'), icon: 'i-lucide-shuffle' },
    tags: { label: t('settings.navTags'), icon: 'i-lucide-tags' },
    logs: { label: t('settings.navLogs'), icon: 'i-lucide-scroll-text' }
  }
  return allowedTabs.value.map(id => ({ id, ...labels[id] }))
})

const tabPageHeader = computed(() => {
  const headers: Record<SettingsTab, { icon: string, title: string, subtitle: string }> = {
    users: { icon: 'i-lucide-users', title: locale.value === 'zh-CN' ? '用户管理' : 'Users', subtitle: locale.value === 'zh-CN' ? '账号、配额与存储权限' : 'Accounts, quotas and storage access' },
    maintenance: { icon: 'i-lucide-wrench', title: locale.value === 'zh-CN' ? '数据维护' : 'Maintenance', subtitle: locale.value === 'zh-CN' ? '回收站、备份、日志保留与存储健康' : 'Trash, backups, log retention and storage health' },
    upload: { icon: 'i-lucide-image', title: locale.value === 'zh-CN' ? '上传与图片' : 'Upload & images', subtitle: locale.value === 'zh-CN' ? '上传限制、浏览器偏好与服务端处理' : 'Upload limits, browser preferences and server processing' },
    about: { icon: 'i-lucide-info', title: locale.value === 'zh-CN' ? '关于 PicHost' : 'About PicHost', subtitle: locale.value === 'zh-CN' ? '版本更新、运行信息及项目链接' : 'Version, runtime information and project links' },
    basic: {
      icon: 'i-lucide-settings',
      title: t('settings.navBasic'),
      subtitle: locale.value === 'zh-CN' ? '配置站点品牌及默认行为' : 'Configure site branding and defaults'
    },
    domains: {
      icon: 'i-lucide-globe',
      title: t('settings.navDomains'),
      subtitle: t('settings.pageSubtitleDomains')
    },
    access: {
      icon: 'i-lucide-shield',
      title: t('settings.navAccess'),
      subtitle: t('settings.pageSubtitleAccess')
    },
    random: { icon: 'i-lucide-shuffle', title: t('random.title'), subtitle: t('random.subtitle') },
    tags: {
      icon: 'i-lucide-tags',
      title: t('settings.navTags'),
      subtitle: t('settings.pageSubtitleTags')
    },
    logs: {
      icon: 'i-lucide-scroll-text',
      title: t('settings.navLogs'),
      subtitle: t('settings.pageSubtitleLogs')
    }
  }
  return headers[activeTab.value]
})

const showSaveBar = computed(() =>
  isAdmin.value && ['upload', 'domains', 'access'].includes(activeTab.value)
)

const checkingRelease = ref(false)

const domainSeparationDocUrl = 'https://muxui.com/posts/pichost-storage-cdn/#reverse-proxy'

const settings = ref<SettingsResponse | null>(null)
const savingServer = ref(false)

const refererDraft = ref('')
const siteBaseUrlDraft = ref('')
const imageBaseUrlDraft = ref('')
const loginVerificationMethodDraft = ref<LoginVerificationMethod>('slider')
const turnstileSiteKeyDraft = ref('')
const turnstileSecretKeyDraft = ref('')
const capApiEndpointDraft = ref('')
const capSecretDraft = ref('')
const cdnRoutesDraft = ref<CdnRoute[]>([])
const domainSeparationDraft = ref(false)
const disableDomainSeparationOpen = ref(false)
const pendingDomainSeparationDisable = ref(false)
const domainSeparationSaveConfirmOpen = ref(false)

const uploadMaxFileSizeMbDraft = ref(10)
const allowedMimeTypesDraft = ref<MimeType[]>([])
const uploadRateIpMaxDraft = ref(60)
const uploadRateTokenMaxDraft = ref(120)
const uploadRateWindowMinutesDraft = ref(15)
const loginRateMaxDraft = ref(10)
const loginRateWindowMinutesDraft = ref(15)
const compressionModeDraft = ref('original')
const webpQualityDraft = ref(80)
const deduplicateDraft = ref(true)
const stripEXIFDraft = ref(false)

interface ReleaseCheckResponse {
  currentVersion: string
  latestVersion: string | null
  updateAvailable: boolean
  releaseUrl: string | null
  checkFailed?: boolean
}

const releaseCheck = ref<ReleaseCheckResponse | null>(null)

function mimeListsEqual(left: readonly string[], right: readonly string[]): boolean {
  return left.slice().sort().join(',') === right.slice().sort().join(',')
}

function pagePatch(): Record<string, unknown> {
  if (!settings.value) return {}
  const s = settings.value
  const changes: Record<string, unknown> = {}
  const put = (key: string, value: unknown, previous: unknown) => {
    if (value !== previous) changes[key] = value
  }
  if (activeTab.value === 'domains') {
    put('domainSeparation', domainSeparationDraft.value, s.domainSeparation)
    put('siteBaseUrl', siteBaseUrlDraft.value.trim(), s.siteBaseUrl)
    put('imageBaseUrl', imageBaseUrlDraft.value.trim(), s.imageBaseUrl)
    if (JSON.stringify(cdnRoutesDraft.value) !== JSON.stringify(s.cdnRoutes ?? [])) changes.cdnRoutes = cdnRoutesDraft.value
  } else if (activeTab.value === 'access') {
    put('allowedRefererHosts', refererDraft.value, s.allowedRefererHosts)
    put('loginVerificationMethod', loginVerificationMethodDraft.value, s.loginVerificationMethod)
    put('turnstileSiteKey', turnstileSiteKeyDraft.value, s.turnstileSiteKey)
    put('turnstileSecretKey', turnstileSecretKeyDraft.value, s.turnstileSecretKey)
    put('capApiEndpoint', capApiEndpointDraft.value, s.capApiEndpoint)
    put('capSecret', capSecretDraft.value, s.capSecret)
    put('loginRateMax', loginRateMaxDraft.value, s.loginRateMax)
    put('loginRateWindowMinutes', loginRateWindowMinutesDraft.value, s.loginRateWindowMinutes)
  } else if (activeTab.value === 'upload') {
    put('uploadMaxFileSizeMb', uploadMaxFileSizeMbDraft.value, s.uploadMaxFileSizeMb)
    if (!mimeListsEqual(allowedMimeTypesDraft.value, s.allowedMimeTypes)) changes.allowedMimeTypes = allowedMimeTypesDraft.value
    put('uploadRateIpMax', uploadRateIpMaxDraft.value, s.uploadRateIpMax)
    put('uploadRateTokenMax', uploadRateTokenMaxDraft.value, s.uploadRateTokenMax)
    put('uploadRateWindowMinutes', uploadRateWindowMinutesDraft.value, s.uploadRateWindowMinutes)
    put('compressionMode', compressionModeDraft.value, s.compressionMode)
    put('webpQuality', webpQualityDraft.value, s.webpQuality)
    put('deduplicateImages', deduplicateDraft.value, s.deduplicateImages)
    put('stripEXIF', stripEXIFDraft.value, s.stripEXIF)
  }
  return changes
}

const hasServerChanges = computed(() => Object.keys(pagePatch()).length > 0)

const domainSeparationWouldActivate = computed(() =>
  willActivateDomainSeparation(
    domainSeparationDraft.value,
    siteBaseUrlDraft.value,
    imageBaseUrlDraft.value
  )
)

const domainSeparationFieldsChanged = computed(() => {
  if (!settings.value) return false
  return domainSeparationDraft.value !== settings.value.domainSeparation
    || siteBaseUrlDraft.value !== settings.value.siteBaseUrl
    || imageBaseUrlDraft.value !== settings.value.imageBaseUrl
})

const needsDomainSeparationSaveConfirm = computed(() =>
  domainSeparationWouldActivate.value && domainSeparationFieldsChanged.value
)

function errorStatus(error: unknown): number {
  if (typeof error === 'object' && error !== null && 'statusCode' in error) {
    return (error as { statusCode: number }).statusCode
  }
  return 0
}

function applySettings(data: SettingsResponse) {
  settings.value = data
  refererDraft.value = data.allowedRefererHosts
  siteBaseUrlDraft.value = data.siteBaseUrl
  imageBaseUrlDraft.value = data.imageBaseUrl
  loginVerificationMethodDraft.value = data.loginVerificationMethod
  turnstileSiteKeyDraft.value = data.turnstileSiteKey
  turnstileSecretKeyDraft.value = data.turnstileSecretKey
  capApiEndpointDraft.value = data.capApiEndpoint
  capSecretDraft.value = data.capSecret
  domainSeparationDraft.value = data.domainSeparation
  cdnRoutesDraft.value = (data.cdnRoutes ?? []).map(route => ({ ...route }))
  uploadMaxFileSizeMbDraft.value = data.uploadMaxFileSizeMb
  allowedMimeTypesDraft.value = [...data.allowedMimeTypes]
  uploadRateIpMaxDraft.value = data.uploadRateIpMax
  uploadRateTokenMaxDraft.value = data.uploadRateTokenMax
  uploadRateWindowMinutesDraft.value = data.uploadRateWindowMinutes
  loginRateMaxDraft.value = data.loginRateMax
  loginRateWindowMinutesDraft.value = data.loginRateWindowMinutes
  compressionModeDraft.value = data.compressionMode
  webpQualityDraft.value = data.webpQuality
  deduplicateDraft.value = data.deduplicateImages
  stripEXIFDraft.value = data.stripEXIF
}

async function patchSettings(body: Record<string, unknown>) {
  const data = await $fetch<SettingsResponse>('/api/settings', {
    method: 'PATCH',
    credentials: 'include',
    body
  })
  applySettings(data)
  return data
}

function handlePatchError(error: unknown, fallback: string) {
  handleAuthError(error)
  if (!isAuthenticated.value) return
  if (errorStatus(error) === 409) {
    toast.add({ title: t('settings.envOverride'), color: 'warning' })
    void loadSettings()
    return
  }
  toast.add({ title: fallback, color: 'error' })
}

function fillDetectedSiteOrigin() {
  if (import.meta.client) siteBaseUrlDraft.value = window.location.origin
}

function onDomainSeparationDraftChange(next: boolean | 'indeterminate') {
  const enabled = next === true
  if (!enabled && domainSeparationDraft.value) {
    pendingDomainSeparationDisable.value = true
    disableDomainSeparationOpen.value = true
    return
  }
  domainSeparationDraft.value = enabled
}

function confirmDisableDomainSeparation() {
  domainSeparationDraft.value = false
  disableDomainSeparationOpen.value = false
  pendingDomainSeparationDisable.value = false
}

function cancelDisableDomainSeparation() {
  disableDomainSeparationOpen.value = false
  pendingDomainSeparationDisable.value = false
}

async function saveServerSettings() {
  if (!isAuthenticated.value || !hasServerChanges.value) return

  if (activeTab.value === 'domains' && domainSeparationDraft.value) {
    if (!siteBaseUrlDraft.value.trim() || !imageBaseUrlDraft.value.trim()) {
      toast.add({ title: t('settings.domainSeparationRequired'), color: 'error' })
      return
    }
  }

  if (activeTab.value === 'domains' && needsDomainSeparationSaveConfirm.value) {
    domainSeparationSaveConfirmOpen.value = true
    return
  }

  await performSaveServerSettings()
}

async function performSaveServerSettings() {
  domainSeparationSaveConfirmOpen.value = false
  if (!isAuthenticated.value || !hasServerChanges.value) return

  if (savingServer.value) return
  savingServer.value = true
  try {
    const bounds: Record<string, [number, number]> = { uploadMaxFileSizeMb: [1, 10], uploadRateIpMax: [1, 1000], uploadRateTokenMax: [1, 5000], uploadRateWindowMinutes: [1, 1440], loginRateMax: [1, 100], loginRateWindowMinutes: [1, 1440], webpQuality: [1, 100] }
    for (const [key, value] of Object.entries(pagePatch())) {
      const range = bounds[key]
      if (range && (typeof value !== 'number' || !Number.isInteger(value) || value < range[0] || value > range[1])) {
        toast.add({ title: locale.value === 'zh-CN' ? '请检查数值范围' : 'Check setting ranges', description: key + ': ' + range.join('–'), color: 'warning' })
        return
      }
    }
    if (activeTab.value === 'upload' && allowedMimeTypesDraft.value.length === 0) {
      toast.add({ title: t('settings.allowedMimeTypesHint'), color: 'error' })
      return
    }

    await patchSettings(pagePatch())
    toast.add({ title: t('settings.saved'), color: 'success' })
  } catch (error: unknown) {
    handlePatchError(error, t('settings.saveFailed'))
  } finally {
    savingServer.value = false
  }
}

async function loadSettings() {
  try {
    const data = await $fetch<SettingsResponse>('/api/settings', {
      credentials: 'include'
    })
    applySettings(data)
  } catch (error: unknown) {
    handleAuthError(error)
    if (isAuthenticated.value) {
      toast.add({ title: t('settings.loadFailed'), color: 'error' })
    }
  }
}

async function checkLatestRelease(options: { notify?: boolean, refresh?: boolean } = {}) {
  const { notify = false, refresh = false } = options
  if (checkingRelease.value) return
  checkingRelease.value = true
  try {
    releaseCheck.value = await $fetch<ReleaseCheckResponse>('/api/version/latest', {
      credentials: 'include',
      query: refresh ? { refresh: '1' } : undefined
    })

    if (!notify) return

    const result = releaseCheck.value
    if (!result?.latestVersion) {
      toast.add({ title: t('settings.checkUpdateFailed'), color: 'error' })
      return
    }
    if (result.updateAvailable) {
      toast.add({
        title: t('settings.updateAvailable', { version: `v${result.latestVersion}` }),
        color: 'warning'
      })
      return
    }
    toast.add({ title: t('settings.upToDate'), color: 'success' })
  } catch {
    releaseCheck.value = { currentVersion: '', latestVersion: null, releaseUrl: null, updateAvailable: false, checkFailed: true }
    if (notify) {
      toast.add({ title: t('settings.checkUpdateFailed'), color: 'error' })
    }
  } finally {
    checkingRelease.value = false
  }
}

const loginVerificationOptions = computed(() => [
  {
    value: 'none' as const,
    label: t('settings.loginVerificationNone'),
    description: t('settings.loginVerificationNoneHint')
  },
  {
    value: 'slider' as const,
    label: t('settings.loginVerificationSlider'),
    description: t('settings.loginVerificationSliderHint')
  },
  {
    value: 'turnstile' as const,
    label: t('settings.loginVerificationTurnstile'),
    description: t('settings.loginVerificationTurnstileHint')
  },
  {
    value: 'cap' as const,
    label: t('settings.loginVerificationCap'),
    description: t('settings.loginVerificationCapHint')
  }
])

function restoreDefaults() {
  if (settings.value) {
    applySettings(settings.value)
  }
  toast.add({ title: t('settings.restoredDefaults'), color: 'success' })
}

async function loadPage() {
  if (isAdmin.value) {
    await loadSettings()
    if (activeTab.value === 'about') await checkLatestRelease()
  }
}

function ensureValidTab() {
  if (!isAuthenticated.value || (isAdmin.value && !settings.value)) return
  if (route.query.tab && !parseTab(route.query.tab)) {
    void router.replace({ query: { tab: defaultTab.value } })
  }
}

onMounted(async () => {
  const status = await fetchStatus()
  if (!status.initialized) {
    await navigateTo('/setup')
    return
  }
  await checkSession()
  if (!isAuthenticated.value) {
    return
  }
  await loadPage()
  ensureValidTab()
})

watch(isAuthenticated, async (authed, prev) => {
  if (authed && prev === false) {
    await nextTick()
    await loadPage()
    ensureValidTab()
  } else if (!authed) {
    settings.value = null
    releaseCheck.value = null
  }
})

watch(() => route.query.tab, () => {
  ensureValidTab()
  if (isAdmin.value && isAuthenticated.value && activeTab.value === 'about' && !releaseCheck.value) void checkLatestRelease()
})

watch(isAdmin, () => {
  ensureValidTab()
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
        <div class="flex min-h-[36rem] flex-col lg:flex-row lg:items-stretch">
          <SettingsSidebar
            v-model="activeTab"
            :items="sidebarItems"
          />

          <div class="flex min-w-0 flex-1 flex-col bg-default">
            <div class="min-w-0 flex-1 p-3 text-sm sm:p-6">
              <SettingsPageHeader
                v-if="activeTab !== 'logs'"
                :icon="tabPageHeader.icon"
                :title="tabPageHeader.title"
                :subtitle="tabPageHeader.subtitle"
              />

              <SettingsBasicPanel v-if="activeTab === 'basic' && isAdmin" />
              <div
                v-else-if="activeTab === 'about' && isAdmin"
              >
                <SettingsPanel v-if="settings">
                  <SettingsSection :title="t('settings.systemInfo')">
                    <SettingsGroup>
                      <SettingsSystemInfo
                        :app-version="settings.appVersion"
                        :update-available="!!releaseCheck?.updateAvailable"
                        :latest-version="releaseCheck?.latestVersion ?? null"
                        :release-url="releaseCheck?.releaseUrl ?? null"
                        :checking="checkingRelease"
                        :check-failed="!!releaseCheck?.checkFailed"
                        @check-update="checkLatestRelease({ notify: true, refresh: true })"
                      />
                    </SettingsGroup>
                  </SettingsSection>
                  <SettingsMaintenancePanel mode="runtime" />
                  <SettingsSection :title="locale === 'zh-CN' ? '项目链接' : 'Project links'">
                    <div class="flex flex-wrap gap-2 py-4">
                      <UButton
                        to="https://muxui.com/projects/pichost"
                        target="_blank"
                        rel="noopener noreferrer"
                        color="neutral"
                        variant="outline"
                        icon="i-lucide-globe"
                        :label="locale === 'zh-CN' ? '项目官网' : 'Website'"
                      />
                      <UButton
                        to="https://github.com/O96u/PicHost"
                        target="_blank"
                        rel="noopener noreferrer"
                        color="neutral"
                        variant="outline"
                        icon="i-lucide-github"
                        label="GitHub"
                      />
                      <UButton
                        to="https://github.com/O96u/PicHost/issues"
                        target="_blank"
                        rel="noopener noreferrer"
                        color="neutral"
                        variant="outline"
                        icon="i-lucide-message-square"
                        :label="locale === 'zh-CN' ? '问题反馈' : 'Feedback'"
                      />
                    </div>
                  </SettingsSection>
                </SettingsPanel>
                <div
                  v-else
                  class="flex justify-center py-16"
                >
                  <UIcon
                    name="i-lucide-loader-circle"
                    class="size-6 animate-spin text-muted"
                  />
                </div>
              </div>

              <div
                v-else-if="activeTab === 'upload' && isAdmin"
              >
                <SettingsPanel v-if="settings">
                  <SettingsSection
                    :title="locale === 'zh-CN' ? '上传限制' : 'Upload limits'"
                    :hint="t('settings.uploadLimitsHint')"
                  >
                    <SettingsGroup>
                      <SettingsUploadPolicyFields
                        v-model:upload-max-file-size-mb="uploadMaxFileSizeMbDraft"
                        v-model:allowed-mime-types="allowedMimeTypesDraft"
                        v-model:upload-rate-ip-max="uploadRateIpMaxDraft"
                        v-model:upload-rate-token-max="uploadRateTokenMaxDraft"
                        v-model:upload-rate-window-minutes="uploadRateWindowMinutesDraft"
                        part="upload-preference"
                        :upload-max-file-size-mb-source="settings.uploadMaxFileSizeMbSource"
                        :allowed-mime-types-source="settings.allowedMimeTypesSource"
                        :upload-rate-ip-max-source="settings.uploadRateIpMaxSource"
                        :upload-rate-token-max-source="settings.uploadRateTokenMaxSource"
                        :upload-rate-window-minutes-source="settings.uploadRateWindowMinutesSource"
                        :mime-type-options="settings.mimeTypeOptions"
                      />
                    </SettingsGroup>
                  </SettingsSection>

                  <SettingsSection :title="locale === 'zh-CN' ? '服务端图片处理' : 'Server image processing'">
                    <SettingsGroup>
                      <div class="grid gap-4 py-4 sm:grid-cols-2">
                        <UFormField :label="locale === 'zh-CN' ? '压缩策略' : 'Compression'">
                          <USelect
                            v-model="compressionModeDraft"
                            :items="[{ label: locale === 'zh-CN' ? '保留原图' : 'Original', value: 'original' }, { label: 'WebP', value: 'webp' }, { label: locale === 'zh-CN' ? '智能压缩' : 'Smart compression', value: 'smart' }]"
                            class="w-full"
                          />
                        </UFormField>
                        <UFormField :label="locale === 'zh-CN' ? 'WebP 质量' : 'WebP quality'">
                          <UInput
                            v-model.number="webpQualityDraft"
                            type="number"
                            :min="1"
                            :max="100"
                            :disabled="compressionModeDraft === 'original'"
                            class="w-full"
                          />
                        </UFormField>
                      </div>
                      <SettingsToggleRow
                        v-model="deduplicateDraft"
                        :title="locale === 'zh-CN' ? '图片去重' : 'Deduplicate images'"
                      />
                      <SettingsToggleRow
                        v-model="stripEXIFDraft"
                        :title="locale === 'zh-CN' ? '清理 EXIF' : 'Strip EXIF'"
                      />
                    </SettingsGroup>
                  </SettingsSection>
                </SettingsPanel>
              </div>

              <div
                v-else-if="activeTab === 'domains' && isAdmin"
              >
                <SettingsPanel v-if="settings">
                  <SettingsSection :title="t('settings.domainSettings')">
                    <div class="divide-y divide-default">
                      <p
                        v-if="settings.runtime.currentOrigin"
                        class="py-4 text-xs text-primary"
                      >
                        <span class="rounded-lg bg-primary/5 px-3 py-2 inline-block">
                          {{ t('settings.runtimeDetected', { url: settings.runtime.currentOrigin }) }}
                        </span>
                      </p>
                      <p class="py-3 text-xs leading-relaxed text-muted">
                        {{ settings.runtime.trustedProxy ? (locale === 'zh-CN' ? '可信反向代理已识别；仍需确保转发头由代理覆盖。' : 'Trusted reverse proxy detected; ensure forwarded headers are overwritten.') : (locale === 'zh-CN' ? '当前未识别可信代理。若经 HTTPS 反代，请保留原 Host，填写公网地址；若需识别转发头和真实 IP，请配置可信代理地址。' : 'No trusted proxy detected. Preserve Host and configure the public URL for HTTPS termination; configure trusted proxies for forwarded headers and client IP.') }}
                      </p>
                      <p
                        v-if="settings.runtime.proxyPeer"
                        class="pb-3 text-xs text-muted break-all"
                      >
                        {{ t('settings.proxyPeer') }}: {{ settings.runtime.proxyPeer }} · TRUSTED_PROXY_CIDRS
                      </p>
                      <SettingsToggleRow
                        :model-value="domainSeparationDraft"
                        :title="t('setup.domainSeparation')"
                        :hint="t('setup.domainSeparationHint')"
                        @update:model-value="onDomainSeparationDraftChange"
                      />
                      <div
                        v-if="domainSeparationDraft"
                        class="py-4"
                      >
                        <div class="flex flex-col gap-3 rounded-xl border border-warning/30 bg-warning/5 px-4 py-3 sm:flex-row sm:items-start">
                          <UIcon
                            name="i-lucide-triangle-alert"
                            class="mt-0.5 size-4 shrink-0 text-warning"
                          />
                          <div class="min-w-0 flex-1">
                            <p class="text-sm font-medium text-warning">
                              {{ t('settings.domainSeparationProxyTitle') }}
                            </p>
                            <p class="mt-1 text-xs leading-relaxed text-warning/90">
                              {{ t('settings.domainSeparationProxyBody') }}
                            </p>
                          </div>
                          <a
                            :href="domainSeparationDocUrl"
                            target="_blank"
                            rel="noopener noreferrer"
                            class="shrink-0 text-xs text-primary hover:underline sm:pt-0.5"
                          >
                            {{ t('setup.domainSeparationProxyExample') }} →
                          </a>
                        </div>
                        <UAlert
                          v-if="settings.runtime.hostRole === 'unknown'"
                          color="warning"
                          variant="subtle"
                          icon="i-lucide-triangle-alert"
                          :title="t('settings.hostRoleUnknown')"
                          class="mt-4"
                        />
                      </div>
                    </div>
                  </SettingsSection>

                  <SettingsSection :title="t('settings.imageDomainSection')">
                    <div class="grid gap-4 sm:grid-cols-2 sm:divide-x sm:divide-default">
                      <SettingsGroup>
                        <div class="space-y-3 py-4 sm:pr-4">
                          <div class="flex flex-wrap items-center gap-2">
                            <p class="text-sm font-medium text-highlighted">
                              {{ t('settings.siteBaseUrl') }}
                            </p>
                            <UBadge
                              color="success"
                              variant="subtle"
                              size="xs"
                            >
                              {{ t('settings.badgeEnabled') }}
                            </UBadge>
                          </div>
                          <p class="text-xs leading-relaxed text-muted">
                            {{ domainSeparationDraft ? t('settings.siteBaseUrlRoleHint') : (locale === 'zh-CN' ? '可选：填写实际公网访问地址（含 HTTPS），留空自动检测。' : 'Optional public site origin (including HTTPS); leave empty to detect.') }}
                          </p>
                          <div class="flex gap-2">
                            <UInput
                              v-model="siteBaseUrlDraft"
                              size="sm"
                              :placeholder="t('settings.siteBaseUrlPlaceholder')"
                              class="min-w-0 flex-1 font-mono"
                            />
                            <UButton
                              v-if="settings.runtime.currentOrigin"
                              :label="t('settings.fillDetectedOrigin')"
                              color="neutral"
                              variant="outline"
                              size="sm"
                              class="shrink-0"
                              @click="fillDetectedSiteOrigin"
                            />
                          </div>
                          <p
                            v-if="settings.effectiveSiteBaseUrl"
                            class="truncate rounded-lg bg-muted/30 px-3 py-2 text-xs text-muted"
                            :title="settings.effectiveSiteBaseUrl"
                          >
                            {{ t('settings.siteBaseUrlActive', { url: settings.effectiveSiteBaseUrl }) }}
                          </p>
                        </div>
                      </SettingsGroup>

                      <SettingsGroup>
                        <div class="space-y-3 py-4 sm:pl-4">
                          <div class="flex flex-wrap items-center gap-2">
                            <p class="text-sm font-medium text-highlighted">
                              {{ t('settings.imageBaseUrl') }}
                            </p>
                            <UBadge
                              color="success"
                              variant="subtle"
                              size="xs"
                            >
                              {{ t('settings.badgeEnabled') }}
                            </UBadge>
                          </div>
                          <p class="text-xs leading-relaxed text-muted">
                            {{ domainSeparationDraft ? t('settings.imageBaseUrlRoleHint') : t('settings.imageBaseUrlSingleHint') }}
                          </p>
                          <UInput
                            v-model="imageBaseUrlDraft"
                            size="sm"
                            :placeholder="t('settings.imageBaseUrlPlaceholder')"
                            class="w-full font-mono"
                          />
                          <p
                            v-if="settings.effectiveImageBaseUrl"
                            class="truncate rounded-lg bg-muted/30 px-3 py-2 text-xs text-muted"
                            :title="settings.effectiveImageBaseUrl"
                          >
                            {{ t('settings.imageBaseUrlActive', { url: settings.effectiveImageBaseUrl }) }}
                          </p>
                        </div>
                      </SettingsGroup>
                    </div>
                  </SettingsSection>
                  <SettingsCdnRoutes
                    v-model="cdnRoutesDraft"
                    :separation="domainSeparationDraft"
                  />
                </SettingsPanel>
                <div
                  v-else
                  class="flex justify-center py-16"
                >
                  <UIcon
                    name="i-lucide-loader-circle"
                    class="size-6 animate-spin text-muted"
                  />
                </div>
              </div>

              <div
                v-else-if="activeTab === 'access' && isAdmin"
                class="settings-referer-section"
              >
                <SettingsPanel v-if="settings">
                  <SettingsPlainSection
                    :title="t('settings.refererProtection')"
                    :hint="t('settings.refererHint')"
                  >
                    <template #badge>
                      <UBadge
                        :color="refererDraft.trim() ? 'success' : 'neutral'"
                        variant="subtle"
                        size="xs"
                      >
                        {{ refererDraft.trim() ? t('settings.refererEnabled') : t('settings.refererUnrestricted') }}
                      </UBadge>
                    </template>

                    <div class="grid gap-5 lg:grid-cols-[minmax(0,1fr)_12rem] xl:grid-cols-[minmax(0,1fr)_14rem]">
                      <div class="min-w-0 space-y-3">
                        <label class="block text-sm font-medium text-highlighted">
                          {{ t('settings.refererDomainsLabel') }}
                        </label>
                        <UTextarea
                          v-model="refererDraft"
                          size="sm"
                          :placeholder="t('settings.refererPlaceholder')"
                          :rows="7"
                          :autoresize="false"
                          class="settings-referer-field w-full font-mono"
                        />
                        <div class="flex gap-2 rounded-lg border border-info/20 bg-info/5 px-3 py-2.5 text-xs leading-relaxed text-muted">
                          <UIcon
                            name="i-lucide-info"
                            class="mt-0.5 size-3.5 shrink-0 text-info"
                          />
                          <span>{{ t('settings.refererTip') }}</span>
                        </div>
                      </div>

                      <div class="space-y-4 border-l border-default pl-4">
                        <div>
                          <p class="text-sm font-medium text-highlighted">
                            {{ t('settings.refererExamplesTitle') }}
                          </p>
                          <p class="mt-2 font-mono text-xs text-muted">
                            {{ t('settings.refererExamplesSample') }}
                          </p>
                        </div>
                        <div>
                          <p class="text-sm font-medium text-highlighted">
                            {{ t('settings.refererScenarioTitle') }}
                          </p>
                          <ul class="mt-2 list-disc space-y-1 pl-4 text-xs leading-relaxed text-muted">
                            <li>{{ t('settings.refererScenario1') }}</li>
                            <li>{{ t('settings.refererScenario2') }}</li>
                            <li>{{ t('settings.refererScenario3') }}</li>
                            <li>{{ t('settings.refererScenario4') }}</li>
                          </ul>
                        </div>
                      </div>
                    </div>
                  </SettingsPlainSection>

                  <SettingsSection
                    :title="t('settings.loginVerification')"
                    :hint="t('settings.loginVerificationHint')"
                  >
                    <SettingsGroup>
                      <SettingsRadioGroup
                        v-model="loginVerificationMethodDraft"
                        :items="loginVerificationOptions"
                      />
                      <div
                        v-if="loginVerificationMethodDraft === 'turnstile'"
                        class="py-4"
                      >
                        <div class="space-y-3 rounded-xl border border-default bg-muted/20 p-4">
                          <div class="space-y-2">
                            <label class="text-sm font-medium text-highlighted">
                              {{ t('settings.turnstileSiteKey') }}
                            </label>
                            <UInput
                              v-model="turnstileSiteKeyDraft"
                              size="sm"
                              :placeholder="t('settings.turnstileSiteKeyPlaceholder')"
                              class="w-full font-mono"
                            />
                          </div>
                          <div class="space-y-2">
                            <label class="text-sm font-medium text-highlighted">
                              {{ t('settings.turnstileSecretKey') }}
                            </label>
                            <UInput
                              v-model="turnstileSecretKeyDraft"
                              type="password"
                              size="sm"
                              :placeholder="t('settings.turnstileSecretKeyPlaceholder')"
                              class="w-full font-mono"
                            />
                          </div>
                        </div>
                      </div>
                      <div
                        v-else-if="loginVerificationMethodDraft === 'cap'"
                        class="py-4"
                      >
                        <div class="space-y-3 rounded-xl border border-default bg-muted/20 p-4">
                          <div class="space-y-2">
                            <label class="text-sm font-medium text-highlighted">
                              {{ t('settings.capApiEndpoint') }}
                            </label>
                            <UInput
                              v-model="capApiEndpointDraft"
                              size="sm"
                              :placeholder="t('settings.capApiEndpointPlaceholder')"
                              class="w-full font-mono"
                            />
                          </div>
                          <div class="space-y-2">
                            <label class="text-sm font-medium text-highlighted">
                              {{ t('settings.capSecretKey') }}
                            </label>
                            <UInput
                              v-model="capSecretDraft"
                              type="password"
                              size="sm"
                              :placeholder="t('settings.capSecretKeyPlaceholder')"
                              class="w-full font-mono"
                            />
                          </div>
                        </div>
                      </div>
                    </SettingsGroup>
                  </SettingsSection>

                  <SettingsSection
                    :title="t('settings.rateLimits')"
                    :hint="t('settings.loginRateLimitsHint')"
                  >
                    <SettingsGroup>
                      <SettingsUploadPolicyFields
                        v-model:login-rate-max="loginRateMaxDraft"
                        v-model:login-rate-window-minutes="loginRateWindowMinutesDraft"
                        part="login-rate"
                        :login-rate-max-source="settings.loginRateMaxSource"
                        :login-rate-window-minutes-source="settings.loginRateWindowMinutesSource"
                      />
                    </SettingsGroup>
                  </SettingsSection>
                </SettingsPanel>
                <div
                  v-else
                  class="flex justify-center py-16"
                >
                  <UIcon
                    name="i-lucide-loader-circle"
                    class="size-6 animate-spin text-muted"
                  />
                </div>
              </div>

              <SettingsUsersPanel v-else-if="activeTab === 'users' && isAdmin" />
              <SettingsMaintenancePanel v-else-if="activeTab === 'maintenance' && isAdmin" />
              <SettingsRandomPanel v-else-if="activeTab === 'random' && isAdmin" />
              <SettingsTagsPanel v-else-if="activeTab === 'tags'" />

              <SettingsLogsPanel v-else-if="activeTab === 'logs'" />
            </div>

            <SettingsServerFooter
              v-if="showSaveBar && settings"
              :has-changes="hasServerChanges"
              :saving="savingServer"
              @save="saveServerSettings"
              @restore="restoreDefaults"
            />
          </div>
        </div>
      </section>
    </AppShell>

    <UModal
      :open="disableDomainSeparationOpen"
      :title="t('settings.disableDomainSeparationTitle')"
      :description="t('settings.disableDomainSeparationDesc')"
      @update:open="(v) => { if (!v) cancelDisableDomainSeparation() }"
    >
      <template #footer>
        <div class="flex justify-end gap-2">
          <UButton
            :label="t('common.cancel')"
            color="neutral"
            variant="outline"
            @click="cancelDisableDomainSeparation"
          />
          <UButton
            :label="t('settings.disableDomainSeparationConfirm')"
            color="warning"
            @click="confirmDisableDomainSeparation"
          />
        </div>
      </template>
    </UModal>

    <UModal
      :open="domainSeparationSaveConfirmOpen"
      :title="t('domainSeparationConfirm.title')"
      :description="t('domainSeparationConfirm.description')"
      @update:open="(v) => { if (!v) domainSeparationSaveConfirmOpen = false }"
    >
      <template #footer>
        <div class="flex justify-end gap-2">
          <UButton
            :label="t('common.cancel')"
            color="neutral"
            variant="outline"
            @click="() => { domainSeparationSaveConfirmOpen = false }"
          />
          <UButton
            :label="t('domainSeparationConfirm.confirm')"
            color="warning"
            :loading="savingServer"
            @click="performSaveServerSettings"
          />
        </div>
      </template>
    </UModal>
  </div>
</template>

<style scoped>
.settings-referer-section {
  min-width: 0;
}

.settings-referer-field :deep(textarea),
.settings-referer-field :deep(> div) {
  box-sizing: border-box;
  width: 100%;
  min-width: 0;
}

.settings-referer-field :deep(textarea) {
  min-height: 5.5rem;
  resize: none;
}
</style>
