<script setup lang="ts">
import { parseDate, today } from '@internationalized/date'

const props = defineProps<{
  label: string
  disabled?: boolean
  min?: string
  max?: string
}>()
const model = defineModel<string>({ required: true })
const { locale } = useI18n()
const open = ref(false)
const value = computed(() => model.value ? parseDate(model.value) : undefined)
const minDate = computed(() => props.min ? parseDate(props.min) : undefined)
const maxDate = computed(() => props.max ? parseDate(props.max) : undefined)
const { branding } = useSiteBranding()
const currentDate = computed(() => today(branding.value.siteTimeZone))
const canSelectToday = computed(() => (!minDate.value || currentDate.value.compare(minDate.value) >= 0) && (!maxDate.value || currentDate.value.compare(maxDate.value) <= 0))

function select(value: unknown) {
  if (!value || typeof value !== 'object') return
  const date = String(value)
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) return
  if ((props.min && date < props.min) || (props.max && date > props.max)) return
  model.value = date
  open.value = false
}
function clear() {
  model.value = ''
  open.value = false
}
</script>

<template>
  <UPopover v-model:open="open">
    <UButton
      type="button"
      color="neutral"
      variant="outline"
      size="sm"
      icon="i-lucide-calendar-days"
      :disabled="disabled"
      :aria-label="label"
      :label="model || label"
      class="w-full justify-start"
      :class="model ? 'tabular-nums' : 'text-muted'"
    />
    <template #content>
      <div class="space-y-2 p-3">
        <UCalendar
          :model-value="value"
          :min-value="minDate"
          :max-value="maxDate"
          :locale="locale"
          @update:model-value="select"
        />
        <div class="flex items-center justify-between gap-2 border-t border-default pt-2">
          <UButton
            type="button"
            color="neutral"
            variant="ghost"
            size="sm"
            :disabled="!model"
            :label="locale === 'zh-CN' ? '清除' : 'Clear'"
            @click="clear"
          />
          <UButton
            type="button"
            variant="soft"
            size="sm"
            :disabled="!canSelectToday"
            :label="locale === 'zh-CN' ? '今天' : 'Today'"
            @click="select(currentDate)"
          />
        </div>
      </div>
    </template>
  </UPopover>
</template>
