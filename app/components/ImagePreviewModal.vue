<script setup lang="ts">
import type { ImageItem } from '~/types/image'
import type { CopyFormat } from '~/composables/useUploadPreferences'
import { buildImageBbcode, formatImageDimensions } from '~/utils/image-display'

const props = withDefaults(defineProps<{
  open: boolean
  image: ImageItem | null
  showStorage?: boolean
  showTags?: boolean
  deleting?: boolean
  allowDelete?: boolean
}>(), {
  showStorage: false,
  showTags: false,
  allowDelete: true
})

const emit = defineEmits<{
  'update:open': [value: boolean]
  'delete': []
  'changed': []
}>()

const toast = useToast()

const { formatFileSize } = useFileSize()
const { t, locale } = useI18n()
const { copyFormat } = useUploadPreferences()
const { routes, selectedCdn, options: cdnOptions, loadCdnRoutes, routeImage, measureRoutes } = useCdnRoutes()
const previewCdn = ref('')
const routedImage = computed(() => props.image ? routeImage(props.image, previewCdn.value) : null)

const detailName = ref('')
const detailExpiry = ref('')
const originalExpiry = ref('')
const zoomed = ref(false)
const moreInfo = ref(false)
const replaceInput = ref<HTMLInputElement | null>(null)
const { branding } = useSiteBranding()
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const detailBusy = ref(false)
const editOpen = ref(false)
function beginDetails() {
  detailName.value = props.image?.displayName || ''
  originalExpiry.value = props.image?.expiresAt || ''
  detailExpiry.value = originalExpiry.value
  editOpen.value = true
}
async function saveDetails() {
  if (!props.image) return
  detailBusy.value = true
  try {
    const body: { key: string, displayName: string, expiresAt?: string } = { key: props.image.key, displayName: detailName.value }
    if (detailExpiry.value !== originalExpiry.value) {
      if (detailExpiry.value && !(Date.parse(detailExpiry.value) > Date.now())) {
        toast.add({ title: tr('请选择未来的时间', 'Choose a future time'), color: 'error' })
        return
      }
      body.expiresAt = detailExpiry.value
    }
    await $fetch('/api/images/details' as string, { method: 'PATCH', body })
    editOpen.value = false
    emit('changed')
    emit('update:open', false)
  } catch {
    toast.add({ title: locale.value === 'zh-CN' ? '保存失败' : 'Save failed', color: 'error' })
  } finally {
    detailBusy.value = false
  }
}
const replacement = ref<{ file: File, key: string } | null>(null)
const replaceConfirmOpen = ref(false)
function replaceImage(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || !props.image) return
  replacement.value = { file, key: props.image.key }
  replaceConfirmOpen.value = true
}
async function confirmReplace() {
  if (!replacement.value || detailBusy.value || replacement.value.key !== props.image?.key) return
  const { file, key } = replacement.value
  detailBusy.value = true
  try {
    const body = new FormData()
    body.append('file', file)
    await $fetch('/api/images/replace' as string, { method: 'POST', query: { key }, body })
    emit('changed')
    emit('update:open', false)
  } catch {
    toast.add({ title: locale.value === 'zh-CN' ? '替换失败（仅限本地同格式）' : 'Replacement failed (local, same format only)', color: 'error' })
  } finally {
    detailBusy.value = false
    replaceConfirmOpen.value = false
    replacement.value = null
  }
}
const naturalWidth = ref<number | null>(null)
const naturalHeight = ref<number | null>(null)
const dimensionsLoaded = ref(false)
const embedFormat = ref<CopyFormat>('url')

const embedFormatItems = computed(() => [
  { label: t('copy.url'), value: 'url' as const },
  { label: t('copy.markdown'), value: 'markdown' as const },
  { label: t('copy.html'), value: 'html' as const },
  { label: t('copy.bbcode'), value: 'bbcode' as const }
])

function formatDate(value: string) {
  const date = new Date(value)
  if (!Number.isFinite(date.getTime())) return '—'
  return new Intl.DateTimeFormat(locale.value, {
    dateStyle: 'medium', timeStyle: 'short', timeZone: branding.value.siteTimeZone, hour12: false
  }).format(date)
}
const uploadedLabel = computed(() => props.image ? formatDate(props.image.uploadedAt) : '—')
const expiryLabel = computed(() => props.image?.expiresAt ? formatDate(props.image.expiresAt) : tr('永久有效', 'Unlimited'))
const expired = computed(() => Boolean(props.image?.expiresAt && Date.parse(props.image.expiresAt) <= Date.now()))
const sizeLabel = computed(() => {
  if (!props.image) return '—'
  return t('image.previewSizeDetail', {
    size: formatFileSize(props.image.size),
    bytes: props.image.size.toLocaleString(locale.value)
  })
})

const bbcodeValue = computed(() => {
  if (!props.image) return ''
  return buildImageBbcode(routedImage.value?.url ?? props.image.url)
})

const previewValue = computed(() => {
  if (!props.image) return ''
  switch (embedFormat.value) {
    case 'markdown':
      return routedImage.value?.markdown ?? props.image.markdown
    case 'html':
      return routedImage.value?.html ?? props.image.html
    case 'bbcode':
      return bbcodeValue.value
    default:
      return routedImage.value?.url ?? props.image.url
  }
})

const copySuccessTitle = computed(() => {
  switch (embedFormat.value) {
    case 'markdown':
      return t('copy.copiedMarkdown')
    case 'html':
      return t('copy.copiedHtml')
    case 'bbcode':
      return t('copy.copiedBbcode')
    default:
      return t('copy.copiedUrl')
  }
})

const storageIcon = computed(() =>
  props.image?.storage?.type === 'local' ? 'i-lucide-hard-drive' : 'i-lucide-cloud'
)

const uploadSourceTag = computed(() => {
  switch (props.image?.uploadSource) {
    case 'web':
      return t('stats.tagWeb')
    case 'api':
      return t('stats.tagApi')
    default:
      return null
  }
})

const uploadSourceIcon = computed(() => {
  switch (props.image?.uploadSource) {
    case 'web':
      return 'i-lucide-globe'
    case 'api':
      return 'i-lucide-code-xml'
    default:
      return null
  }
})

const dimensionsLabel = computed(() => {
  const formatted = formatImageDimensions(props.image?.width || naturalWidth.value, props.image?.height || naturalHeight.value)
  if (formatted) return formatted
  return dimensionsLoaded.value ? '—' : t('image.previewDimensionsUnknown')
})

watch(() => props.image?.key, () => {
  editOpen.value = false
  zoomed.value = false
  moreInfo.value = false
  naturalWidth.value = null
  naturalHeight.value = null
  dimensionsLoaded.value = false
})

watch(() => props.open, (open) => {
  if (open) {
    embedFormat.value = copyFormat.value
    previewCdn.value = selectedCdn.value
    void loadCdnRoutes().then(() => {
      if (!routes.value.some(route => route.origin === previewCdn.value)) previewCdn.value = ''
      void measureRoutes()
    })
    editOpen.value = false
    zoomed.value = false
    moreInfo.value = false
  }
})

function selectEmbedFormat(value: CopyFormat) {
  embedFormat.value = value
  copyFormat.value = value
}

function openInNewTab() {
  if (!props.image?.url) return
  window.open(props.image.url, '_blank', 'noopener,noreferrer')
}

function downloadOriginal() {
  if (!props.image?.url) return
  const link = document.createElement('a')
  link.href = props.image.url
  link.download = props.image.originalName || 'image'
  link.rel = 'noopener'
  link.click()
}

function requestDelete() {
  emit('delete')
}

function onImageLoad(event: Event) {
  const img = event.target as HTMLImageElement
  naturalWidth.value = img.naturalWidth
  naturalHeight.value = img.naturalHeight
  dimensionsLoaded.value = true
}
</script>

<template>
  <UModal
    :open="open && !!image"
    :title="t('image.previewTitle')"
    :description="t('image.previewSubtitle')"
    :ui="{ content: 'w-[calc(100vw-1.5rem)] max-w-5xl max-h-[92dvh] overflow-hidden', body: 'min-h-0 overflow-y-auto', footer: 'shrink-0' }"
    @update:open="emit('update:open', $event)"
  >
    <template
      v-if="image"
      #body
    >
      <div
        class="min-w-0 space-y-5"
        data-testid="image-details-body"
      >
        <div class="grid min-w-0 gap-5 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)] lg:items-start">
          <section class="min-w-0 space-y-2">
            <div
              class="preview-checkerboard flex items-center justify-center overflow-auto rounded-xl border border-default p-3"
              :class="zoomed ? 'max-h-[45dvh]' : 'h-[min(36dvh,23rem)]'"
            >
              <img
                :src="image.url"
                :alt="image.originalName"
                :class="zoomed ? 'max-w-none self-start' : 'size-full object-contain'"
                @load="onImageLoad"
              >
            </div>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-xs text-muted">{{ dimensionsLabel }} · {{ formatFileSize(image.size) }}</span>
              <div class="flex flex-wrap gap-1">
                <UButton
                  color="neutral"
                  variant="ghost"
                  size="sm"
                  :icon="zoomed ? 'i-lucide-zoom-out' : 'i-lucide-zoom-in'"
                  :label="zoomed ? tr('适应窗口', 'Fit') : tr('原始大小', 'Actual size')"
                  @click="zoomed = !zoomed"
                />
                <UButton
                  color="neutral"
                  variant="ghost"
                  size="sm"
                  icon="i-lucide-external-link"
                  :label="t('image.previewOpen')"
                  @click="openInNewTab"
                />
                <UButton
                  color="neutral"
                  variant="ghost"
                  size="sm"
                  icon="i-lucide-download"
                  :label="t('image.previewDownload')"
                  @click="downloadOriginal"
                />
              </div>
            </div>
          </section>

          <section
            class="min-w-0 space-y-3"
            data-testid="image-details-info"
          >
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div class="min-w-0 flex-1">
                <h3 class="break-all text-base font-semibold text-highlighted">
                  {{ image.displayName || image.originalName }}
                </h3>
                <div class="mt-2 flex flex-wrap gap-1.5">
                  <UBadge
                    color="neutral"
                    variant="subtle"
                    size="xs"
                  >
                    {{ image.contentType }}
                  </UBadge>
                  <UBadge
                    v-if="uploadSourceTag"
                    color="neutral"
                    variant="subtle"
                    size="xs"
                  >
                    <UIcon
                      v-if="uploadSourceIcon"
                      :name="uploadSourceIcon"
                      class="size-3"
                    />
                    {{ uploadSourceTag }}
                  </UBadge>
                </div>
              </div>
              <UButton
                v-if="image.sha256 !== undefined && allowDelete && !editOpen"
                size="sm"
                variant="outline"
                icon="i-lucide-square-pen"
                data-testid="image-details-edit"
                :label="tr('编辑信息', 'Edit details')"
                @click="beginDetails"
              />
            </div>

            <div
              v-if="editOpen"
              class="space-y-3 rounded-lg border border-default bg-muted/30 p-3"
              data-testid="image-details-editor"
            >
              <UFormField :label="tr('显示名称', 'Display name')">
                <UInput
                  v-model="detailName"
                  maxlength="255"
                  class="w-full"
                />
              </UFormField>
              <UFormField :label="tr('有效期', 'Expiry')">
                <AppDateTimePicker v-model="detailExpiry" />
              </UFormField>
              <div class="flex justify-end gap-2">
                <UButton
                  size="sm"
                  color="neutral"
                  variant="outline"
                  :disabled="detailBusy"
                  :label="tr('取消', 'Cancel')"
                  @click="editOpen = false"
                />
                <UButton
                  size="sm"
                  data-testid="image-details-save"
                  :loading="detailBusy"
                  :label="tr('保存', 'Save')"
                  @click="saveDetails"
                />
              </div>
            </div>
            <dl
              v-else
              class="divide-y divide-default text-sm"
            >
              <div class="flex gap-3 py-2">
                <dt class="w-24 shrink-0 text-muted">
                  {{ t('image.previewUploadedAt') }}
                </dt>
                <dd class="min-w-0 flex-1">
                  {{ uploadedLabel }}
                </dd>
              </div>
              <div class="flex gap-3 py-2">
                <dt class="w-24 shrink-0 text-muted">
                  {{ tr('有效期', 'Expiry') }}
                </dt>
                <dd
                  class="min-w-0 flex-1"
                  :class="expired ? 'text-error' : ''"
                  data-testid="image-details-expiry"
                >
                  {{ expiryLabel }}
                </dd>
              </div>
              <div
                v-if="showStorage && image.storage"
                class="flex gap-3 py-2"
              >
                <dt class="w-24 shrink-0 text-muted">
                  {{ t('image.previewStorage') }}
                </dt>
                <dd class="flex min-w-0 flex-1 items-center gap-1.5 break-all">
                  <UIcon
                    :name="storageIcon"
                    class="size-4 shrink-0 text-muted"
                  />
                  {{ image.storage.name }}
                </dd>
              </div>
              <div
                v-if="image.owner"
                class="flex gap-3 py-2"
              >
                <dt class="w-24 shrink-0 text-muted">
                  {{ t('image.previewOwner') }}
                </dt>
                <dd class="min-w-0 flex-1 break-all">
                  {{ image.owner.username }}
                </dd>
              </div>
              <div
                v-if="showTags"
                class="flex gap-3 py-2"
              >
                <dt class="w-20 shrink-0 text-muted">
                  {{ t('tags.column') }}
                </dt>
                <dd class="min-w-0 flex-1">
                  <div
                    v-if="image.tags?.length"
                    class="flex flex-wrap gap-1.5"
                  >
                    <TagBadge
                      v-for="tag in image.tags"
                      :key="tag.id"
                      :tag="tag"
                    />
                  </div>
                  <span
                    v-else
                    class="inline-flex rounded-md border border-dashed border-default px-2 py-0.5 text-xs text-muted"
                  >
                    {{ t('tags.unlabeled') }}
                  </span>
                </dd>
              </div>
            </dl>
            <UButton
              color="neutral"
              variant="ghost"
              size="sm"
              :icon="moreInfo ? 'i-lucide-chevron-up' : 'i-lucide-chevron-down'"
              :label="tr('更多文件信息', 'More file information')"
              :aria-expanded="moreInfo"
              @click="moreInfo = !moreInfo"
            />
            <dl
              v-if="moreInfo"
              class="space-y-2 rounded-lg bg-muted/40 p-3 text-xs"
            >
              <div class="flex gap-3">
                <dt class="w-24 shrink-0 text-muted">
                  {{ t('image.previewOriginalName') }}
                </dt>
                <dd class="min-w-0 flex-1 break-all">
                  {{ image.originalName }}
                </dd>
              </div>
              <div class="flex gap-3">
                <dt class="w-24 shrink-0 text-muted">
                  {{ t('image.previewSize') }}
                </dt>
                <dd>{{ sizeLabel }}</dd>
              </div>
              <div class="flex gap-3">
                <dt class="w-24 shrink-0 text-muted">
                  {{ t('image.previewKey') }}
                </dt>
                <dd class="flex min-w-0 flex-1 items-start gap-2">
                  <span class="min-w-0 flex-1 break-all font-mono">{{ image.key }}</span>
                  <CopyButton
                    icon-only
                    icon="i-lucide-copy"
                    color="neutral"
                    variant="ghost"
                    :label="t('common.copy')"
                    :value="image.key"
                  />
                </dd>
              </div>
            </dl>
            <section
              class="min-w-0 space-y-2 border-t border-default pt-3"
              data-testid="image-details-links"
            >
              <div class="flex flex-wrap items-center justify-between gap-2">
                <h3 class="text-sm font-semibold">
                  {{ t('image.previewLinks') }}
                </h3>
                <USelect
                  v-if="routes.length"
                  v-model="previewCdn"
                  :items="cdnOptions"
                  size="sm"
                  class="w-full sm:max-w-56"
                  :aria-label="tr('图片 CDN', 'Image CDN')"
                />
              </div>
              <div class="grid grid-cols-2 gap-1 rounded-lg bg-muted/50 p-1 sm:grid-cols-4">
                <UButton
                  v-for="item in embedFormatItems"
                  :key="item.value"
                  size="sm"
                  class="justify-center"
                  :variant="embedFormat === item.value ? 'solid' : 'ghost'"
                  :color="embedFormat === item.value ? 'primary' : 'neutral'"
                  :label="item.label"
                  @click="selectEmbedFormat(item.value)"
                />
              </div>
              <div class="flex min-w-0 items-center gap-2">
                <UInput
                  :model-value="previewValue"
                  readonly
                  size="sm"
                  class="min-w-0 flex-1 font-mono text-xs"
                  data-testid="image-details-link"
                />
                <CopyButton
                  :label="t('common.copy')"
                  :value="previewValue"
                  :success-title="copySuccessTitle"
                />
              </div>
            </section>
          </section>
        </div>
      </div>
    </template>

    <template
      v-if="image"
      #footer
    >
      <div class="flex w-full flex-wrap items-center justify-between gap-2">
        <div>
          <template v-if="image.sha256 !== undefined && allowDelete && image.storage?.type === 'local'">
            <input
              ref="replaceInput"
              type="file"
              :accept="image.contentType"
              class="hidden"
              :disabled="detailBusy"
              @change="replaceImage"
            >
            <UButton
              color="neutral"
              variant="outline"
              size="sm"
              icon="i-lucide-refresh-cw"
              :disabled="detailBusy || editOpen"
              :label="tr('替换原图', 'Replace original')"
              @click="replaceInput?.click()"
            />
          </template>
        </div>
        <UButton
          v-if="allowDelete"
          :label="t('common.delete')"
          icon="i-lucide-trash-2"
          color="error"
          variant="outline"
          size="sm"
          :loading="deleting"
          :disabled="detailBusy || editOpen"
          @click="requestDelete"
        />
      </div>
    </template>
  </UModal>
  <UModal
    v-model:open="replaceConfirmOpen"
    :title="tr('替换原图', 'Replace original')"
    :description="tr('替换现有文件并保留直链，原文件将被覆盖。', 'Replace the existing file and keep its URL. The original will be overwritten.')"
    :dismissible="!detailBusy"
  >
    <template #footer>
      <UButton
        color="neutral"
        variant="outline"
        :disabled="detailBusy"
        :label="t('common.cancel')"
        @click="replaceConfirmOpen = false"
      />
      <UButton
        color="error"
        :loading="detailBusy"
        :label="tr('确认替换', 'Replace')"
        @click="confirmReplace"
      />
    </template>
  </UModal>
</template>

<style scoped>
.preview-checkerboard {
  background-color: var(--ui-bg-muted);
  background-image:
    linear-gradient(45deg, color-mix(in oklab, var(--ui-border) 28%, transparent) 25%, transparent 25%),
    linear-gradient(-45deg, color-mix(in oklab, var(--ui-border) 28%, transparent) 25%, transparent 25%),
    linear-gradient(45deg, transparent 75%, color-mix(in oklab, var(--ui-border) 28%, transparent) 75%),
    linear-gradient(-45deg, transparent 75%, color-mix(in oklab, var(--ui-border) 28%, transparent) 75%);
  background-size: 14px 14px;
  background-position: 0 0, 0 7px, 7px -7px, -7px 0;
}
</style>
