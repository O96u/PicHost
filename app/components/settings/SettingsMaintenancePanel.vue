<script setup lang="ts">
const props = withDefaults(defineProps<{ mode?: 'maintenance' | 'runtime' }>(), { mode: 'maintenance' })
const { locale } = useI18n()
const toast = useToast()
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const draft = reactive({ trashEnabled: true, trashRetentionDays: 7, logRetentionDays: 30, backupIntervalHours: 0, backupKeepCount: 7, backupKeepDays: 30, storageHealthIntervalMinutes: 60 })
const ready = ref(false)
const loadFailed = ref(false)
const saved = ref<typeof draft | null>(null)
const dirty = computed(() => saved.value !== null && Object.keys(draft).some(key => draft[key as keyof typeof draft] !== saved.value?.[key as keyof typeof draft]))
const saving = ref(false)
const runtimeInfo = ref<{ version: string, goVersion: string, os: string, arch: string, heapBytes: number, goroutines: number, uptimeSeconds: number } | null>(null)
const { formatFileSize } = useFileSize()
const fields = computed(() => [
  { key: 'trashRetentionDays', label: tr('回收站保留天数', 'Trash days'), min: 1, max: 365 },
  { key: 'logRetentionDays', label: tr('日志保留天数', 'Log retention days'), min: 0, max: 3650 },
  { key: 'backupIntervalHours', label: tr('图片备份间隔', 'Image backup interval'), min: 0, max: 720 },
  { key: 'backupKeepCount', label: tr('定时备份保留份数', 'Scheduled backup count'), min: 1, max: 100 },
  { key: 'backupKeepDays', label: tr('定时备份保留天数', 'Backup retention days'), min: 0, max: 3650 },
  { key: 'storageHealthIntervalMinutes', label: tr('健康检查间隔', 'Health check interval'), min: 5, max: 1440 }
] as const)
const groups = computed(() => [
  { title: tr('回收站', 'Trash'), hint: tr('保留天数仅影响新删除图片；关闭回收站不会清空已有图片。', 'Retention changes apply to new deletions; disabling trash does not empty it.'), keys: ['trashRetentionDays'] },
  { title: tr('操作日志', 'Activity logs'), hint: tr('超过保留期限的日志会自动清理。', 'Logs older than the retention period are automatically removed.'), keys: ['logRetentionDays'] },
  { title: tr('定时备份', 'Scheduled backups'), hint: tr('定时备份图片与索引，不含整站配置；0 小时关闭，失败后最迟 15 分钟重试（受调度周期影响）。', 'Scheduled image and index backups, not encrypted full-site backups.'), keys: ['backupIntervalHours', 'backupKeepCount', 'backupKeepDays'] },
  { title: tr('存储健康检查', 'Storage health'), hint: tr('定期检测已配置的存储连接状态。', 'Periodically check configured storage connections.'), keys: ['storageHealthIntervalMinutes'] }
])
async function load() {
  loadFailed.value = false
  try {
    if (props.mode === 'runtime') {
      runtimeInfo.value = await $fetch('/api/admin/runtime')
      ready.value = true
      return
    }
    const data = await $fetch<typeof draft & { goFeatures?: boolean }>('/api/settings')
    if (!data.goFeatures) {
      loadFailed.value = true
      return
    }
    for (const key of Object.keys(draft) as Array<keyof typeof draft>) Object.assign(draft, { [key]: data[key] })
    saved.value = { ...draft }
    ready.value = true
  } catch {
    loadFailed.value = true
    toast.add({ title: tr('加载失败', 'Load failed'), color: 'error' })
  }
}
async function save() {
  if (fields.value.some(field => !Number.isInteger(draft[field.key]) || draft[field.key] < field.min || draft[field.key] > field.max)) {
    toast.add({ title: tr('请检查设置数值范围', 'Check setting ranges'), color: 'warning' })
    return
  }
  if (!dirty.value || saving.value) return
  saving.value = true
  try {
    await $fetch('/api/settings', { method: 'PATCH', body: Object.fromEntries(Object.entries(draft).filter(([key, value]) => value !== saved.value?.[key as keyof typeof draft])) })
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
  <div
    v-if="ready"
    class="space-y-4"
  >
    <SettingsSection
      v-for="group in (mode === 'maintenance' ? groups : [])"
      :key="group.keys[0]"
      :title="group.title"
      :hint="group.hint"
    >
      <div class="divide-y divide-default">
        <div
          v-if="group.keys.includes('trashRetentionDays')"
          class="flex items-center justify-between gap-4 py-4"
        >
          <div>
            <p class="text-sm font-medium">
              {{ tr('启用回收站', 'Enable trash') }}
            </p>
            <p class="mt-1 text-xs text-muted">
              {{ tr('关闭后，新删除的图片将直接移除。', 'When disabled, newly deleted images are removed immediately.') }}
            </p>
          </div>
          <USwitch
            v-model="draft.trashEnabled"
            :disabled="saving"
            :aria-label="tr('启用回收站', 'Enable trash')"
          />
        </div>
        <div
          v-for="field in fields.filter(f => group.keys.includes(f.key))"
          :key="field.key"
          class="flex flex-col gap-2 py-3 sm:flex-row sm:items-center sm:justify-between"
        >
          <div class="min-w-0">
            <p class="text-sm font-medium">
              {{ field.label }}
            </p>
            <p
              v-if="['logRetentionDays', 'backupIntervalHours', 'backupKeepDays'].includes(field.key)"
              class="mt-1 text-xs text-muted"
            >
              {{ field.key === 'logRetentionDays' ? tr('0 表示不自动清理', '0 disables cleanup') : field.key === 'backupIntervalHours' ? tr('0 表示关闭定时备份', '0 disables scheduled backups') : tr('0 表示不限天数', '0 means unlimited days') }}
            </p>
          </div>
          <div class="flex items-center gap-2">
            <UInput
              v-model.number="draft[field.key]"
              type="number"
              :min="field.min"
              :max="field.max"
              :aria-label="field.label"
              :disabled="saving || (field.key === 'trashRetentionDays' && !draft.trashEnabled) || (['backupKeepCount', 'backupKeepDays'].includes(field.key) && draft.backupIntervalHours === 0)"
              class="w-28 tabular-nums"
            />
            <span class="w-12 text-xs text-muted">
              {{ field.key === 'backupKeepCount' ? tr('份', 'copies') : field.key === 'backupIntervalHours' ? tr('小时', 'hours') : field.key === 'storageHealthIntervalMinutes' ? tr('分钟', 'min') : tr('天', 'days') }}
            </span>
          </div>
        </div>
      </div>
    </SettingsSection>
    <div
      v-if="mode === 'maintenance'"
      class="flex flex-wrap items-center justify-end gap-2"
    >
      <UButton
        color="neutral"
        variant="outline"
        :disabled="!dirty || saving"
        :label="tr('撤销修改', 'Discard changes')"
        @click="saved && Object.assign(draft, saved)"
      />
      <UButton
        icon="i-lucide-save"
        :disabled="!dirty"
        :loading="saving"
        :label="tr('保存设置', 'Save settings')"
        @click="save"
      />
    </div>
    <SettingsSection
      v-if="runtimeInfo"
      :title="tr('运行信息', 'Runtime information')"
      :hint="tr('当前服务的运行环境及资源使用快照。', 'Snapshot of the service environment and resource usage.')"
    >
      <template #action>
        <UButton
          icon="i-lucide-refresh-cw"
          color="neutral"
          variant="ghost"
          size="sm"
          :label="tr('刷新', 'Refresh')"
          @click="load"
        />
      </template>
      <dl class="grid grid-cols-2 gap-4 py-4 text-sm lg:grid-cols-4">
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
            {{ Math.floor(runtimeInfo.uptimeSeconds / 3600) }} {{ tr('小时', 'h') }} {{ Math.floor(runtimeInfo.uptimeSeconds % 3600 / 60) }} {{ tr('分钟', 'min') }}
          </dd>
        </div>
        <div>
          <dt class="text-xs text-muted">
            {{ tr('数据库', 'Database') }}
          </dt>
          <dd class="mt-1 font-medium">
            SQLite
          </dd>
        </div>
      </dl>
    </SettingsSection>
  </div>
  <div
    v-else-if="loadFailed"
    class="flex flex-col items-center gap-3 py-8 text-sm text-muted"
  >
    {{ tr('加载失败', 'Load failed') }}
    <UButton
      color="neutral"
      variant="outline"
      :label="tr('重试', 'Retry')"
      @click="load"
    />
  </div>
  <p
    v-else
    class="text-sm text-muted"
  >
    {{ tr('正在加载设置…', 'Loading settings…') }}
  </p>
</template>
