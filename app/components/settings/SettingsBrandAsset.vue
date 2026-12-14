<script setup lang="ts">
import defaultLogo from '~/assets/image/logo-light.png'

const props = defineProps<{
  label: string
  size: number
  kind: 'logo' | 'favicon'
  disabled?: boolean
}>()
const model = defineModel<string>({ required: true })
const busy = defineModel<boolean>('busy', { required: true })
const { locale } = useI18n()
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const input = ref<HTMLInputElement | null>(null)
const error = ref('')
const preview = computed(() => model.value ? 'data:image/png;base64,' + model.value : props.kind === 'logo' ? defaultLogo : '/favicon.png')

async function choose(event: Event) {
  const target = event.target as HTMLInputElement
  const file = target.files?.[0]
  target.value = ''
  if (!file || busy.value || props.disabled) return
  error.value = ''
  if (!['image/png', 'image/jpeg', 'image/webp'].includes(file.type) || file.size > 2 * 1024 * 1024) {
    error.value = tr('请选择不超过 2 MiB 的 PNG、JPEG 或 WebP 图片。', 'Choose a PNG, JPEG or WebP image up to 2 MiB.')
    return
  }
  busy.value = true
  try {
    const bitmap = await createImageBitmap(file)
    try {
      const canvas = document.createElement('canvas')
      canvas.width = canvas.height = props.size
      const context = canvas.getContext('2d')
      if (!context) throw new Error('Canvas unavailable')
      const scale = Math.min(props.size / bitmap.width, props.size / bitmap.height)
      const width = bitmap.width * scale
      const height = bitmap.height * scale
      context.drawImage(bitmap, (props.size - width) / 2, (props.size - height) / 2, width, height)
      const encoded = canvas.toDataURL('image/png').split(',')[1] || ''
      if (!encoded || encoded.length > 349528) throw new Error('Image too large')
      model.value = encoded
    } finally {
      bitmap.close()
    }
  } catch {
    error.value = tr('图片无法处理，请尝试较小的图片。', 'Unable to process image. Try a smaller image.')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="min-w-0 space-y-3 rounded-lg border border-default p-3">
    <p class="text-sm font-medium">
      {{ label }}
    </p>
    <div class="flex flex-wrap items-center gap-3">
      <div class="flex size-16 shrink-0 items-center justify-center rounded-lg border border-default bg-elevated p-2">
        <img
          :src="preview"
          :alt="label"
          class="size-full object-contain"
        >
      </div>
      <div class="flex min-w-0 flex-1 flex-wrap gap-2">
        <input
          ref="input"
          type="file"
          accept="image/png,image/jpeg,image/webp"
          :aria-label="label"
          :data-testid="'brand-' + kind + '-file'"
          class="hidden"
          :disabled="disabled || busy"
          @change="choose"
        >
        <UButton
          color="neutral"
          variant="outline"
          icon="i-lucide-upload"
          size="sm"
          :loading="busy"
          :disabled="disabled || busy"
          :label="tr('上传', 'Upload')"
          @click="input?.click()"
        />
        <UButton
          color="neutral"
          variant="ghost"
          size="sm"
          :disabled="disabled || busy || !model"
          :label="tr('恢复默认', 'Reset')"
          :data-testid="'brand-' + kind + '-reset'"
          @click="model = ''; error = ''"
        />
      </div>
    </div>
    <p class="text-xs text-muted">
      {{ tr('自动转换为透明画布 PNG，保持比例。', 'Converted to PNG on a transparent canvas, preserving aspect ratio.') }}
      {{ size }} × {{ size }}
    </p>
    <p
      v-if="error"
      class="text-xs text-error"
    >
      {{ error }}
    </p>
  </div>
</template>
