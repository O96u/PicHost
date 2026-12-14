<script setup lang="ts">
import { fromDate, now, parseDateTime, toCalendarDate } from '@internationalized/date'

const model = defineModel<string>({ required: true })
const { locale } = useI18n()
const { branding } = useSiteBranding()
const zone = computed(() => branding.value.siteTimeZone)
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const date = ref('')
const hour = ref('00')
const minute = ref('00')
const open = ref(false)
const error = ref('')
const hours = Array.from({ length: 24 }, (_, i) => String(i).padStart(2, '0'))
const minutes = Array.from({ length: 60 }, (_, i) => String(i).padStart(2, '0'))
const pad = (n: number) => String(n).padStart(2, '0')
const minDate = computed(() => toCalendarDate(now(zone.value)).toString())
function start() {
  const instant = model.value && Number.isFinite(Date.parse(model.value)) ? fromDate(new Date(model.value), zone.value) : fromDate(new Date(Date.now() + 3600000), zone.value)
  date.value = toCalendarDate(instant).toString()
  hour.value = pad(instant.hour)
  minute.value = pad(instant.minute)
  error.value = ''
  open.value = true
}
function apply() {
  error.value = ''
  try {
    const value = parseDateTime(date.value + 'T' + hour.value + ':' + minute.value).toDate(zone.value, 'reject')
    if (value.getTime() <= Date.now()) throw new Error('past')
    model.value = value.toISOString()
    open.value = false
  } catch {
    error.value = tr('请选择有效的未来日期和时间（避免夏令时跳变）。', 'Choose a valid future date and time, avoiding daylight-saving transitions.')
  }
}
const label = computed(() => {
  if (!model.value) return tr('永久有效', 'Unlimited')
  const value = new Date(model.value)
  if (!Number.isFinite(value.getTime())) return tr('无效时间', 'Invalid time')
  return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short', hour12: false, timeZone: zone.value }).format(value)
})
</script>

<template>
  <div class="space-y-2">
    <div class="flex flex-wrap items-center gap-2">
      <UButton
        size="sm"
        :color="model ? 'neutral' : 'primary'"
        :variant="model ? 'outline' : 'solid'"
        :label="tr('永久有效', 'Unlimited')"
        data-testid="expiry-unlimited"
        @click="model = ''; open = false"
      />
      <UButton
        size="sm"
        color="neutral"
        variant="outline"
        icon="i-lucide-calendar-clock"
        :label="tr('指定时间', 'Set expiry')"
        data-testid="expiry-scheduled"
        @click="start"
      />
      <span class="text-xs text-muted">{{ label }}</span>
    </div>
    <div
      v-if="open"
      class="space-y-2 rounded-lg border border-default bg-default p-3"
      data-testid="expiry-editor"
    >
      <AppDatePicker
        v-model="date"
        :label="tr('选择日期', 'Choose date')"
        :min="minDate"
      />
      <div class="grid grid-cols-2 gap-2">
        <UFormField :label="tr('小时', 'Hour')">
          <USelect
            v-model="hour"
            :items="hours"
            size="sm"
            class="w-full"
          />
        </UFormField>
        <UFormField :label="tr('分钟', 'Minute')">
          <USelect
            v-model="minute"
            :items="minutes"
            size="sm"
            class="w-full"
          />
        </UFormField>
      </div>
      <p class="text-xs text-muted">
        {{ tr('站点时区', 'Site time zone') }}: {{ zone }}
      </p>
      <p
        v-if="error"
        class="text-xs text-error"
      >
        {{ error }}
      </p>
      <div class="flex justify-end gap-2">
        <UButton
          size="sm"
          color="neutral"
          variant="ghost"
          :label="tr('取消', 'Cancel')"
          @click="open = false"
        />
        <UButton
          size="sm"
          data-testid="expiry-confirm"
          :label="tr('确认时间', 'Confirm time')"
          @click="apply"
        />
      </div>
    </div>
  </div>
</template>
