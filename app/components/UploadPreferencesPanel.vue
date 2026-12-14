<script setup lang="ts">
const emit = defineEmits<{
  back: []
}>()

const {
  compressEnabled,
  autoCopyMarkdown,
  copyFormat,
  clientWebpQuality,
  clientCompressionMode,
  clientMaxWidth,
  loadPreferences
} = useUploadPreferences()

const { t, locale } = useI18n()
const { routes, selectedCdn, options: cdnOptions, loadCdnRoutes, measureRoutes, selectFastest, measuring } = useCdnRoutes()
const uploadPolicy = useState<{ compressionMode: string, allowedMimeTypes: string[] } | null>('go-upload-policy', () => null)
const serverHandlesCompression = computed(() => !!uploadPolicy.value && (uploadPolicy.value.compressionMode !== 'original' || !uploadPolicy.value.allowedMimeTypes.includes('image/webp')))
const widthOptions = computed(() => [{ label: locale.value === 'zh-CN' ? '保持原始分辨率' : 'Keep original resolution', value: 0 }, ...[1280, 1920, 2560, 3840].map(value => ({ label: value + ' px', value }))])
const modeOptions = computed(() => [
  { label: locale.value === 'zh-CN' ? '有损 WebP' : 'Lossy WebP', value: 'lossy' as const },
  { label: locale.value === 'zh-CN' ? '无损优先' : 'Prefer lossless', value: 'lossless' as const }
])
const backendId = useState<string>('upload-backend-id', () => '')
const backendItems = ref<Array<{ label: string, value: string }>>([])
async function loadBackends() {
  try {
    const data = await $fetch<{ backends: Array<{ id: string, name: string, uploadAllowed?: boolean }>, defaultUploadBackendId?: string }>('/api/storage-backends')
    backendItems.value = data.backends.filter(b => b.uploadAllowed === true).map(b => ({ label: b.name, value: b.id }))
    if (!backendItems.value.some(b => b.value === backendId.value)) {
      backendId.value = backendItems.value.find(b => b.value === data.defaultUploadBackendId)?.value
        ?? backendItems.value[0]?.value
        ?? ''
    }
  } catch {
    backendItems.value = []
    backendId.value = ''
  }
}

const {
  userSettings,
  enabled: userAutoDeleteEnabled,
  daysDraft: userAutoDeleteDaysDraft,
  load: loadUserSettings
} = useUserAutoDeleteSettings()

const copyFormatItems = computed(() => [
  { label: t('copy.url'), value: 'url' as const },
  { label: t('copy.markdown'), value: 'markdown' as const },
  { label: t('copy.html'), value: 'html' as const },
  { label: t('copy.bbcode'), value: 'bbcode' as const }
])

const clientQualityLevel = computed(() => {
  if (clientWebpQuality.value >= 85) return t('preferences.qualityHigh')
  if (clientWebpQuality.value >= 60) return t('preferences.qualityMedium')
  return t('preferences.qualityLow')
})

function setCopyFormat(value: 'url' | 'markdown' | 'html' | 'bbcode') {
  copyFormat.value = value
}

function onClientQualityInput(event: Event) {
  const value = Number((event.target as HTMLInputElement).value)
  clientWebpQuality.value = Number.isFinite(value) ? value : 80
}

onMounted(() => {
  loadPreferences()
  void loadUserSettings()
  void loadBackends()
  void loadCdnRoutes().then(() => measureRoutes())
})
</script>

<template>
  <div
    class="upload-card-surface upload-card-surface--panel flex min-w-0 flex-col"
    data-testid="upload-preferences"
  >
    <div class="flex items-start justify-between gap-3 border-b border-default px-5 py-4 sm:px-6">
      <div class="flex min-w-0 items-start gap-2">
        <UIcon
          name="i-lucide-settings-2"
          class="mt-0.5 size-5 shrink-0 text-primary"
        />
        <div class="min-w-0">
          <h2 class="text-base font-semibold">
            {{ t('preferences.title') }}
          </h2>
          <p class="mt-0.5 text-xs text-muted">
            {{ t('preferences.subtitle') }}
          </p>
        </div>
      </div>
      <UButton
        :label="t('common.back')"
        icon="i-lucide-arrow-left"
        variant="ghost"
        color="neutral"
        size="sm"
        class="shrink-0"
        :aria-label="t('preferences.back')"
        data-testid="upload-preferences-back"
        @click="emit('back')"
      />
    </div>

    <div class="flex min-w-0 flex-col gap-4 p-4 sm:p-6">
      <div
        v-if="backendItems.length"
        class="flex flex-col gap-3 rounded-lg border border-default bg-default/60 p-4 sm:flex-row sm:items-center sm:justify-between"
      >
        <div class="flex min-w-0 items-start gap-3">
          <UIcon
            name="i-lucide-hard-drive"
            class="mt-0.5 size-5 shrink-0 text-primary"
          />
          <div>
            <p class="text-sm font-semibold">
              {{ locale === 'zh-CN' ? '上传存储' : 'Upload storage' }}
            </p>
            <p class="mt-1 text-xs text-muted">
              {{ locale === 'zh-CN' ? '选择新上传图片的目标存储，不影响已有图片。' : 'Choose the destination for new uploads. Existing images are unchanged.' }}
            </p>
          </div>
        </div>
        <USelect
          v-model="backendId"
          :items="backendItems"
          :aria-label="locale === 'zh-CN' ? '上传存储' : 'Upload storage'"
          class="w-full sm:w-52"
          size="sm"
        />
      </div>
      <div
        v-if="routes.length"
        class="flex flex-col gap-3 rounded-lg border border-default bg-default/60 p-4 sm:flex-row sm:items-center sm:justify-between"
      >
        <div>
          <p class="text-sm font-semibold">
            {{ locale === 'zh-CN' ? '图片 CDN' : 'Image CDN' }}
          </p>
          <p class="mt-1 text-xs text-muted">
            {{ locale === 'zh-CN' ? '选择本次会话复制链接的默认线路，不改变存储。' : 'Choose the default link route for this session; storage is unchanged.' }}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <USelect
            v-model="selectedCdn"
            :items="cdnOptions"
            size="sm"
            class="w-full sm:w-52"
            :aria-label="locale === 'zh-CN' ? '图片 CDN' : 'Image CDN'"
          />
          <UButton
            size="sm"
            variant="outline"
            icon="i-lucide-gauge"
            :loading="measuring"
            :label="locale === 'zh-CN' ? '测速并选最快' : 'Test and select fastest'"
            @click="selectFastest"
          />
        </div>
      </div>
      <div class="grid min-w-0 gap-4 lg:grid-cols-3">
        <div class="min-w-0 space-y-4 rounded-lg border border-default bg-default/60 p-4">
          <h3 class="text-sm font-semibold">
            {{ t('preferences.processing') }}
          </h3>

          <label class="flex cursor-pointer items-start gap-2.5">
            <UCheckbox
              v-model="compressEnabled"
              :disabled="serverHandlesCompression"
              data-testid="client-compression-enabled"
              class="mt-0.5"
            />
            <span>
              <span class="block text-sm">{{ t('preferences.clientCompress') }}</span>
              <span class="mt-1 block text-xs leading-relaxed text-muted">
                {{ locale === 'zh-CN' ? '仅处理静态 JPG、PNG，转换为更小的 WebP；上传前确认处理结果。' : 'Convert static JPEG and PNG to smaller WebP files; review the result before uploading.' }}
              </span>
            </span>
          </label>

          <p
            v-if="serverHandlesCompression"
            class="text-xs text-muted"
          >
            {{ locale === 'zh-CN' ? '服务器已启用压缩或禁止 WebP，本地预压缩自动跳过。' : 'Server compression is enabled or WebP is not allowed; client compression is skipped.' }}
          </p>
          <div
            v-if="userSettings"
            class="border-t border-default pt-4"
          >
            <label class="flex cursor-pointer items-start gap-2.5">
              <UCheckbox
                v-model="userAutoDeleteEnabled"
                class="mt-0.5"
              />
              <span class="min-w-0 flex-1">
                <span class="flex flex-wrap items-center gap-x-1.5 gap-y-1 text-sm">
                  <span>{{ t('preferences.autoDeletePrefix') }}</span>
                  <UInput
                    v-model.number="userAutoDeleteDaysDraft"
                    type="number"
                    min="1"
                    max="3650"
                    size="xs"
                    class="w-20 tabular-nums"
                    data-testid="upload-preferences-retention"
                    :disabled="!userAutoDeleteEnabled"
                  />
                  <span>{{ t('preferences.autoDeleteSuffix') }}</span>
                </span>
                <span class="mt-1 block text-xs leading-relaxed text-muted">
                  {{ t('preferences.autoDeleteHint') }}
                </span>
              </span>
            </label>
          </div>
          <div
            v-else
            class="flex justify-center border-t border-default py-4"
          >
            <UIcon
              name="i-lucide-loader-circle"
              class="size-5 animate-spin text-muted"
            />
          </div>
        </div>

        <div class="min-w-0 space-y-4 rounded-lg border border-default bg-default/60 p-4">
          <h3 class="text-sm font-semibold">
            {{ locale === 'zh-CN' ? 'WebP 预压缩设置' : 'WebP compression settings' }}
          </h3>
          <UFormField :label="locale === 'zh-CN' ? '压缩模式' : 'Compression mode'">
            <USelect
              v-model="clientCompressionMode"
              :items="modeOptions"
              :disabled="!compressEnabled || serverHandlesCompression"
              size="sm"
              class="w-full"
            />
          </UFormField>
          <UFormField :label="locale === 'zh-CN' ? '最大宽度' : 'Maximum width'">
            <USelect
              v-model="clientMaxWidth"
              :items="widthOptions"
              :disabled="!compressEnabled || serverHandlesCompression || clientCompressionMode === 'lossless'"
              size="sm"
              class="w-full"
              data-testid="client-compression-width"
            />
          </UFormField>
          <p class="text-xs leading-relaxed text-muted">
            {{ clientCompressionMode === 'lossless' ? (locale === 'zh-CN' ? '保持分辨率，只有浏览器生成真实无损 WebP 且解码像素一致、体积更小时才转换，否则保留原图。元数据可能丢失。' : 'Keep resolution; convert only when a smaller lossless WebP has identical decoded pixels. Metadata may be lost.') : t('preferences.webpQualityHint') }}
          </p>
          <div class="flex items-center justify-between gap-2 text-sm text-muted">
            <span>{{ t('preferences.current', { n: clientWebpQuality }) }}</span>
            <span>{{ clientQualityLevel }}</span>
          </div>
          <input
            type="range"
            min="1"
            max="100"
            :value="clientWebpQuality"
            :disabled="!compressEnabled || serverHandlesCompression || clientCompressionMode === 'lossless'"
            :aria-label="t('preferences.webpQuality')"
            data-testid="upload-preferences-quality"
            class="h-2 w-full cursor-pointer appearance-none rounded-full bg-default accent-primary disabled:cursor-not-allowed disabled:opacity-50"
            @input="onClientQualityInput"
          >
        </div>

        <div class="min-w-0 space-y-4 rounded-lg border border-default bg-default/60 p-4">
          <h3 class="text-sm font-semibold">
            {{ t('preferences.convenience') }}
          </h3>
          <label class="flex cursor-pointer items-start gap-2.5">
            <UCheckbox
              v-model="autoCopyMarkdown"
              class="mt-0.5"
            />
            <span>
              <span class="block text-sm">{{ t('preferences.autoCopy') }}</span>
              <span class="mt-1 block text-xs leading-relaxed text-muted">
                {{ t('preferences.autoCopyHint') }}
              </span>
            </span>
          </label>
          <div
            class="grid min-w-0 grid-cols-2 gap-1 rounded-lg border border-default p-1 xl:grid-cols-4"
            data-testid="upload-preferences-copy-formats"
            :class="autoCopyMarkdown ? '' : 'pointer-events-none opacity-40'"
          >
            <UButton
              v-for="item in copyFormatItems"
              :key="item.value"
              size="xs"
              class="flex-1 justify-center"
              :variant="copyFormat === item.value ? 'solid' : 'ghost'"
              :color="copyFormat === item.value ? 'primary' : 'neutral'"
              :label="item.label"
              :disabled="!autoCopyMarkdown"
              @click="setCopyFormat(item.value)"
            />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
