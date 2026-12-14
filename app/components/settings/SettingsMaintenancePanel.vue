<script setup lang="ts">
const { locale } = useI18n()
const toast = useToast()
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const draft = reactive({ compressionMode: 'original', webpQuality: 80, deduplicateImages: true, stripEXIF: false, trashEnabled: true, trashRetentionDays: 7, defaultUserQuotaMiB: 0, logRetentionDays: 30, backupIntervalHours: 0, backupKeepCount: 7, backupKeepDays: 30, storageHealthIntervalMinutes: 60 })
const ready = ref(false)
const saving = ref(false)
const runtimeInfo = ref<{ version: string, goVersion: string, os: string, arch: string, heapBytes: number, goroutines: number, uptimeSeconds: number } | null>(null)
const { formatFileSize } = useFileSize()
const fields = computed(() => [
  { key: 'webpQuality', label: tr('WebP 质量', 'WebP quality'), min: 1, max: 100 },
  { key: 'trashRetentionDays', label: tr('回收站保留天数', 'Trash days'), min: 1, max: 365 },
  { key: 'defaultUserQuotaMiB', label: tr('默认用户配额 MiB（0 不限）', 'Default quota MiB (0 unlimited)'), min: 0, max: 1048576 },
  { key: 'logRetentionDays', label: tr('日志保留天数（0 不清理）', 'Log days (0 off)'), min: 0, max: 3650 },
  { key: 'backupIntervalHours', label: tr('图片备份间隔小时（0 关闭）', 'Image backup interval hours (0 off)'), min: 0, max: 720 },
  { key: 'backupKeepCount', label: tr('定时备份保留份数', 'Scheduled backup count'), min: 1, max: 100 },
  { key: 'backupKeepDays', label: tr('定时备份保留天数（0 不限）', 'Scheduled backup days (0 unlimited)'), min: 0, max: 3650 },
  { key: 'storageHealthIntervalMinutes', label: tr('健康检查间隔分钟', 'Health interval minutes'), min: 5, max: 1440 }
] as const)
async function load() {
  try {
    const data = await $fetch<typeof draft & { goFeatures?: boolean }>('/api/settings')
    if (!data.goFeatures) return
    for (const key of Object.keys(draft) as Array<keyof typeof draft>) Object.assign(draft, { [key]: data[key] })
    ready.value = true
    runtimeInfo.value = await $fetch('/api/admin/runtime')
  } catch {
    toast.add({ title: tr('加载失败', 'Load failed'), color: 'error' })
  }
}
async function save() {
  saving.value = true
  try {
    await $fetch('/api/settings', { method: 'PATCH', body: { ...draft } })
    toast.add({ title: tr('保存成功', 'Saved'), color: 'success' })
    await load()
  } catch {
    toast.add({ title: tr('保存失败', 'Save failed'), color: 'error' })
  } finally {
    saving.value = false
  }
}
onMounted(load)
</script>

<template>
  <section
    v-if="ready"
    class="space-y-5"
  >
    <UFormField :label="tr('服务端压缩策略', 'Server compression')">
      <USelect
        v-model="draft.compressionMode"
        :items="[{ label: tr('原图', 'Original'), value: 'original' }, { label: 'WebP', value: 'webp' }, { label: tr('智能压缩', 'Smart'), value: 'smart' }]"
      />
    </UFormField>
    <div class="flex flex-wrap gap-4">
      <UCheckbox
        v-model="draft.deduplicateImages"
        :label="tr('图片去重', 'Deduplicate')"
      />
      <UCheckbox
        v-model="draft.stripEXIF"
        :label="tr('清理 EXIF', 'Strip EXIF')"
      />
      <UCheckbox
        v-model="draft.trashEnabled"
        :label="tr('启用回收站', 'Enable trash')"
      />
    </div>
    <div class="grid gap-4 sm:grid-cols-2">
      <UFormField
        v-for="field in fields"
        :key="field.key"
        :label="field.label"
      >
        <UInput
          v-model.number="draft[field.key]"
          type="number"
          :min="field.min"
          :max="field.max"
          class="w-full"
        />
      </UFormField>
    </div>
    <UButton
      :loading="saving"
      :label="tr('保存', 'Save')"
      @click="save"
    />
    <div
      v-if="runtimeInfo"
      class="rounded-xl border border-default p-4 text-sm"
    >
      <h3
        class="mb-2 font-semibold"
      >
        {{ tr('运行信息', 'Runtime information') }}
      </h3>
      <p>
        {{ runtimeInfo.version }} · {{ runtimeInfo.goVersion }} · {{ runtimeInfo.os }}/{{ runtimeInfo.arch }}
      </p>
      <p>
        {{ tr('Go 堆内存', 'Go heap') }}: {{ formatFileSize(runtimeInfo.heapBytes) }} · {{ runtimeInfo.goroutines }} goroutines
      </p>
      <p>
        {{ tr('运行时间', 'Uptime') }}: {{ Math.floor(runtimeInfo.uptimeSeconds / 60) }} min · SQLite
      </p>
    </div>
  </section>
  <p
    v-else
    class="text-sm text-muted"
  >
    {{ tr('该功能需要 Go 后端。', 'This feature requires the Go backend.') }}
  </p>
</template>
