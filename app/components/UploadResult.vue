<script setup lang="ts">
import type { CompressionReport, UploadProgressItem } from '~/types/image'

defineProps<{
  items: UploadProgressItem[]
  busy?: boolean
  awaitingConfirmation?: boolean
}>()

const emit = defineEmits<{ retry: [index: number], confirm: [approved: boolean] }>()
const { t, locale } = useI18n()

function statusLabel(status: UploadProgressItem['status']) {
  switch (status) {
    case 'pending':
      return t('upload.statusPending')
    case 'preparing':
      return locale.value === 'zh-CN' ? '预处理中' : 'Preparing'
    case 'uploading':
      return t('upload.statusUploading')
    case 'success':
      return t('upload.statusSuccess')
    default:
      return t('upload.statusError')
  }
}
function reportLabel(reason: CompressionReport['reason']) {
  const labels: Record<CompressionReport['reason'], [string, string]> = {
    'compressed': ['有损 WebP', 'Lossy WebP'],
    'lossless': ['已验证无损 WebP', 'Verified lossless WebP'],
    'not-smaller': ['压缩未减小体积，保留原图', 'No size reduction; original retained'],
    'unsupported': ['格式不支持预压缩，保留原图', 'Format not supported; original retained'],
    'animated': ['保留动画原图', 'Animation retained'],
    'limit': ['超出客户端处理限制，保留原图', 'Client processing limit; original retained'],
    'encoder': ['编码不可用，保留原图', 'Encoder unavailable; original retained'],
    'lossless-unavailable': ['无法验证无损，保留原图', 'Lossless unavailable; original retained'],
    'server-policy': ['由服务器处理', 'Server processing'],
    'policy-unavailable': ['上传策略不可用，跳过预压缩', 'Policy unavailable; client compression skipped'],
    'webp-disabled': ['服务器不允许 WebP，保留原图', 'WebP not allowed; original retained']
  }
  return labels[reason][locale.value === 'zh-CN' ? 0 : 1]
}

function bytes(value: number) {
  return value >= 1048576 ? (value / 1048576).toFixed(2) + ' MiB' : (value / 1024).toFixed(1) + ' KiB'
}
</script>

<template>
  <div
    v-if="items.length"
    class="space-y-2 rounded-lg border border-default p-4"
  >
    <p class="text-sm font-medium text-muted">
      {{ t('upload.progress') }}
    </p>
    <div
      v-for="(item, index) in items"
      :key="index"
      class="space-y-1"
    >
      <div class="flex items-center justify-between gap-2 text-sm">
        <span class="truncate">{{ item.name }}</span>
        <UBadge
          :color="item.status === 'success' ? 'success' : item.status === 'error' ? 'error' : 'primary'"
          variant="subtle"
          size="xs"
        >
          {{ statusLabel(item.status) }}
        </UBadge>
      </div>
      <div
        v-if="item.compression"
        class="space-y-1 text-xs text-muted"
        data-testid="upload-compression-report"
      >
        <p>{{ reportLabel(item.compression.reason) }} · {{ bytes(item.compression.beforeBytes) }} → {{ bytes(item.compression.afterBytes) }} · {{ locale === 'zh-CN' ? '节省' : 'Saved' }} {{ item.compression.beforeBytes ? ((1 - item.compression.afterBytes / item.compression.beforeBytes) * 100).toFixed(1) : '0' }}%</p>
        <p
          v-if="item.compression.beforeWidth && item.compression.afterWidth"
          data-testid="upload-compression-dimensions"
        >
          {{ item.compression.beforeWidth }} × {{ item.compression.beforeHeight }} → {{ item.compression.afterWidth }} × {{ item.compression.afterHeight }} px
        </p>
      </div>
      <UProgress
        :model-value="item.progress"
        size="xs"
      />
      <UButton
        v-if="item.status === 'error'"
        size="xs"
        variant="ghost"
        icon="i-lucide-refresh-cw"
        :disabled="busy"
        :label="locale === 'zh-CN' ? '重试' : 'Retry'"
        @click="emit('retry', index)"
      />
      <p
        v-if="item.error"
        class="text-xs text-error"
      >
        {{ item.error }}
      </p>
    </div>
    <div
      v-if="awaitingConfirmation"
      class="space-y-2 border-t border-default pt-3"
    >
      <p class="text-xs text-muted">
        {{ locale === 'zh-CN' ? '仅上传以上处理后的文件，原图不会额外保存。转换可能移除元数据。' : 'Only the prepared files will be uploaded; originals are not stored separately. Conversion may remove metadata.' }}
      </p>
      <div class="flex flex-wrap justify-end gap-2">
        <UButton
          size="sm"
          color="neutral"
          variant="outline"
          data-testid="upload-compression-cancel"
          :label="locale === 'zh-CN' ? '取消上传' : 'Cancel upload'"
          @click="emit('confirm', false)"
        />
        <UButton
          size="sm"
          data-testid="upload-compression-confirm"
          :label="locale === 'zh-CN' ? '确认上传' : 'Confirm upload'"
          @click="emit('confirm', true)"
        />
      </div>
    </div>
  </div>
</template>
