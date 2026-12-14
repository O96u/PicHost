<script setup lang="ts">
import { copyText } from '~/utils/copyText'

const props = defineProps<{
  label?: string
  value: string
  iconOnly?: boolean
  icon?: string
  block?: boolean
  successTitle?: string
  variant?: 'solid' | 'outline' | 'soft' | 'subtle' | 'ghost' | 'link'
  color?: 'primary' | 'secondary' | 'success' | 'info' | 'warning' | 'error' | 'neutral'
}>()

const emit = defineEmits<{
  copied: []
}>()

const toast = useToast()
const { t } = useI18n()
const copying = ref(false)

function notifySuccess() {
  toast.add({
    title: props.successTitle ?? (props.label ? t('copy.copiedLabel', { label: props.label }) : t('copy.copied')),
    color: 'success'
  })
  emit('copied')
}

async function copy(event: MouseEvent) {
  if (copying.value || !props.value) return
  copying.value = true

  try {
    await copyText(props.value, event.currentTarget instanceof HTMLElement ? event.currentTarget : null)
    notifySuccess()
  } catch {
    toast.add({ title: t('copy.failedManual'), color: 'error' })
  } finally {
    copying.value = false
  }
}
</script>

<template>
  <UButton
    size="xs"
    :variant="variant ?? 'soft'"
    :color="color"
    :loading="copying"
    :disabled="!value"
    :label="iconOnly ? undefined : label"
    :icon="icon"
    class="cursor-pointer disabled:cursor-not-allowed aria-disabled:cursor-not-allowed"
    :class="block ? 'flex-1 justify-center' : undefined"
    :aria-label="iconOnly ? label : undefined"
    :title="iconOnly ? label : undefined"
    @click="copy"
  />
</template>
