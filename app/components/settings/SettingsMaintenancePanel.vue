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
const groups = computed(() => [
  { title: tr('图片处理', 'Image processing'), icon: 'i-lucide-image', keys: ['webpQuality'] },
  { title: tr('回收站与日志', 'Trash & logs'), icon: 'i-lucide-history', keys: ['trashRetentionDays', 'logRetentionDays'] },
  { title: tr('定时备份', 'Scheduled backups'), icon: 'i-lucide-archive', keys: ['backupIntervalHours', 'backupKeepCount', 'backupKeepDays'] },
  { title: tr('配额与健康检查', 'Quota & health'), icon: 'i-lucide-hard-drive', keys: ['defaultUserQuotaMiB', 'storageHealthIntervalMinutes'] }
])
const compressionOptions = computed(() => [
  { label: tr('保留原图', 'Original'), value: 'original' },
  { label: 'WebP', value: 'webp' },
  { label: tr('智能压缩', 'Smart compression'), value: 'smart' }
])
const compressionHelp = computed(() => draft.compressionMode === 'original'
  ? tr('保留原有图片格式；启用 EXIF 清理时仍会处理元数据。', 'Keep the original format; EXIF removal still processes metadata when enabled.')
  : draft.compressionMode === 'webp'
    ? tr('对支持的图片进行 WebP 转换。', 'Convert supported images to WebP.')
    : tr('自动选择更合适的编码，尽量避免增大文件。', 'Choose a suitable encoding without unnecessarily increasing file size.'))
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
  if (fields.value.some(field => !Number.isInteger(draft[field.key]) || draft[field.key] < field.min || draft[field.key] > field.max)) {
    toast.add({ title: tr('请检查设置数值范围', 'Check setting ranges'), color: 'warning' })
    return
  }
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
    class="space-y-4"
  >
    <section
      v-for="(group, index) in groups"
      :key="group.icon"
      class="space-y-4 rounded-xl border border-default p-4 sm:p-5"
    >
      <h3 class="flex items-center gap-2 text-sm font-semibold">
        <UIcon
          :name="group.icon"
          class="size-5 text-primary"
        />
        {{ group.title }}
      </h3>
      <template v-if="index === 0">
        <UFormField
          :label="tr('服务端压缩策略', 'Server compression')"
          :description="compressionHelp"
        >
          <USelect
            v-model="draft.compressionMode"
            :items="compressionOptions"
            class="w-full sm:max-w-xs"
          />
        </UFormField>
        <div class="grid gap-3 sm:grid-cols-2">
          <UCheckbox
            v-model="draft.deduplicateImages"
            :label="tr('图片去重', 'Deduplicate')"
          />
          <UCheckbox
            v-model="draft.stripEXIF"
            :label="tr('清理 EXIF', 'Strip EXIF')"
          />
        </div>
      </template>
      <UCheckbox
        v-if="index === 1"
        v-model="draft.trashEnabled"
        :label="tr('启用回收站', 'Enable trash')"
      />
      <div class="grid gap-4 sm:grid-cols-2">
        <UFormField
          v-for="field in fields.filter(f => group.keys.includes(f.key))"
          :key="field.key"
          :label="field.label"
        >
          <UInput
            v-model.number="draft[field.key]"
            type="number"
            :min="field.min"
            :max="field.max"
            :disabled="(field.key === 'webpQuality' && draft.compressionMode === 'original') || (field.key === 'trashRetentionDays' && !draft.trashEnabled) || (['backupKeepCount', 'backupKeepDays'].includes(field.key) && draft.backupIntervalHours === 0)"
            class="w-full"
          />
        </UFormField>
      </div>
    </section>
    <div class="flex justify-end">
      <UButton
        icon="i-lucide-save"
        :loading="saving"
        :label="tr('保存设置', 'Save settings')"
        @click="save"
      />
    </div>
    <section
      v-if="runtimeInfo"
      class="space-y-4 rounded-xl border border-default bg-elevated/50 p-4 sm:p-5"
    >
      <h3 class="flex items-center gap-2 text-sm font-semibold">
        <UIcon
          name="i-lucide-activity"
          class="size-5 text-primary"
        />
        {{ tr('运行信息', 'Runtime information') }}
      </h3>
      <dl class="grid grid-cols-2 gap-4 text-sm lg:grid-cols-4">
        <div>
          <dt class="text-xs text-muted">
            {{ tr('版本', 'Version') }}
          </dt>
          <dd class="mt-1 font-medium">
            {{ runtimeInfo.version }}
          </dd>
        </div>
        <div>
          <dt class="text-xs text-muted">
            {{ tr('运行环境', 'Runtime') }}
          </dt>
          <dd class="mt-1 font-medium">
            {{ runtimeInfo.goVersion }} · {{ runtimeInfo.os }}/{{ runtimeInfo.arch }}
          </dd>
        </div>
        <div>
          <dt class="text-xs text-muted">
            {{ tr('Go 堆内存', 'Go heap') }}
          </dt>
          <dd class="mt-1 font-medium tabular-nums">
            {{ formatFileSize(runtimeInfo.heapBytes) }}
          </dd>
          <dd class="text-xs text-muted">
            {{ runtimeInfo.goroutines }} goroutines
          </dd>
        </div>
        <div>
          <dt class="text-xs text-muted">
            {{ tr('运行时间', 'Uptime') }}
          </dt>
          <dd class="mt-1 font-medium tabular-nums">
            {{ Math.floor(runtimeInfo.uptimeSeconds / 60) }} min
          </dd>
          <dd class="text-xs text-muted">
            SQLite
          </dd>
        </div>
      </dl>
    </section>
  </section>
  <p
    v-else
    class="text-sm text-muted"
  >
    {{ tr('正在加载设置…', 'Loading settings…') }}
  </p>
</template>
