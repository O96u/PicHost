<script setup lang="ts">
const props = withDefaults(defineProps<{ src: string, fallback?: string, alt: string, contain?: boolean, lazy?: boolean, previewable?: boolean }>(), { fallback: '', contain: false, lazy: true })
const emit = defineEmits<{ preview: [] }>()
const { locale } = useI18n()
const attempt = ref(0)
const failed = ref(false)
const revision = ref(0)
const source = computed(() => attempt.value === 0 ? props.src : props.fallback || props.src)
watch(() => [props.src, props.fallback], () => {
  attempt.value = 0
  failed.value = false
  revision.value++
})
function onError() {
  if (!attempt.value && props.fallback && props.fallback !== props.src) attempt.value = 1
  else failed.value = true
}
function retry() {
  attempt.value = 0
  failed.value = false
  revision.value++
}
</script>

<template>
  <div class="relative flex size-full min-h-0 min-w-0 items-center justify-center overflow-hidden">
    <img
      v-if="!failed"
      :key="revision + ':' + attempt"
      :src="source"
      :alt="alt"
      :loading="lazy ? 'lazy' : 'eager'"
      :class="[contain ? 'size-full object-contain' : 'size-full object-cover', previewable ? 'cursor-zoom-in' : '']"
      :role="previewable ? 'button' : undefined"
      :tabindex="previewable ? 0 : undefined"
      @click="previewable && emit('preview')"
      @keydown.enter="previewable && emit('preview')"
      @keydown.space.prevent="previewable && emit('preview')"
      @error="onError"
    >
    <button
      v-else
      type="button"
      class="flex size-full cursor-pointer flex-col items-center justify-center gap-1 text-xs text-muted hover:text-primary"
      :aria-label="locale === 'zh-CN' ? '重新加载图片' : 'Retry image'"
      @click.stop="retry"
    >
      <UIcon name="i-lucide-refresh-cw" class="size-4" />
      <span>{{ locale === 'zh-CN' ? '重试' : 'Retry' }}</span>
    </button>
  </div>
</template>
