<script setup lang="ts">
const props = defineProps<{
  open: boolean
  count: number
  loading?: boolean
  softDelete?: boolean
  permanent?: boolean
  retentionDays?: number
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'confirm': []
}>()

const { t, locale } = useI18n()

const description = computed(() => {
  if (props.permanent) {
    return locale.value === 'zh-CN'
      ? `彻底删除 ${props.count} 张图片及远端文件？此操作不可撤销。`
      : `Permanently delete ${props.count} image(s) and remote files? This cannot be undone.`
  }
  if (props.softDelete) {
    return locale.value === 'zh-CN'
      ? `将 ${props.count} 张图片移入回收站，直链暂时失效，${props.retentionDays ?? 7} 天后清理。`
      : `Move ${props.count} image(s) to trash. Links become inactive; purge after ${props.retentionDays ?? 7} days.`
  }
  return t('delete.confirmDesc', { count: props.count })
})

function close() {
  emit('update:open', false)
}

function confirm() {
  emit('confirm')
}
</script>

<template>
  <UModal
    :open="open"
    :title="permanent ? (locale === 'zh-CN' ? '彻底删除图片' : 'Permanently delete images') : t('delete.confirmTitle')"
    :description="description"
    @update:open="emit('update:open', $event)"
  >
    <template #footer>
      <div class="flex justify-end gap-2">
        <UButton
          :label="t('common.cancel')"
          :disabled="loading"
          color="neutral"
          variant="outline"
          @click="close"
        />
        <UButton
          :label="t('delete.confirm')"
          color="error"
          :loading="loading"
          @click="confirm"
        />
      </div>
    </template>
  </UModal>
</template>
