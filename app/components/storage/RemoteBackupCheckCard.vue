<script setup lang="ts">
const props = defineProps<{
  archiveName: string
  options: { label: string, value: string }[]
  disabled: boolean
  operation: 'export' | 'verify' | 'copy' | 'audit' | 'database' | null
}>()

const backendId = defineModel<string>('backendId', { required: true })
const emit = defineEmits<{ copy: [], audit: [], databaseCheck: [] }>()
const { locale } = useI18n()
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const validBackend = computed(() => props.options.some(item => item.value === backendId.value))
</script>

<template>
  <article
    class="flex h-full min-w-0 flex-col rounded-xl border border-default bg-elevated p-4 sm:p-5"
    data-testid="remote-backup-card"
  >
    <header class="flex items-start gap-3">
      <div class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-info/10 text-info">
        <UIcon
          name="i-lucide-database"
          class="size-5"
        />
      </div>
      <div class="min-w-0">
        <h3 class="text-base font-semibold">
          {{ tr('远程备份与数据检查', 'Remote backup & data checks') }}
        </h3>
        <p class="mt-0.5 text-sm text-muted">
          {{ tr('复制加密备份，检查数据完整性。', 'Copy encrypted backups and check data integrity.') }}
        </p>
      </div>
    </header>

    <div class="mt-4 min-w-0 space-y-4">
      <div class="min-w-0 rounded-lg bg-muted/25 px-3 py-2.5 text-sm">
        <p class="text-xs text-muted">
          {{ tr('当前选中的加密备份', 'Selected encrypted backup') }}
        </p>
        <p
          class="mt-1 break-all font-medium"
          :title="archiveName || undefined"
          data-testid="remote-backup-selected"
        >
          {{ archiveName || tr('尚未选择备份', 'No backup selected') }}
        </p>
      </div>
      <UFormField
        :label="tr('目标 S3 存储', 'Target S3 storage')"
        :help="!options.length ? tr('请先添加并启用 S3 兼容存储。', 'Add and enable an S3-compatible backend first.') : tr('复制备份不会删除本地文件。', 'The local backup is retained.')"
      >
        <USelect
          v-model="backendId"
          :items="options"
          :disabled="disabled || !options.length"
          :placeholder="tr('选择目标 S3', 'Select target S3')"
          :ui="{ value: 'truncate', itemLabel: 'break-all whitespace-normal', content: 'max-w-[calc(100vw-2rem)]' }"
          class="w-full min-w-0"
          size="md"
          data-testid="remote-backup-target"
        />
      </UFormField>
      <UButton
        type="button"
        icon="i-lucide-cloud-upload"
        color="neutral"
        variant="outline"
        size="sm"
        class="w-full justify-center sm:w-auto"
        :loading="operation === 'copy'"
        :disabled="disabled || !archiveName || !validBackend"
        :label="tr('复制到 S3', 'Copy to S3')"
        data-testid="remote-backup-copy"
        @click="emit('copy')"
      />
    </div>

    <div class="mt-4 space-y-3 border-t border-default pt-4">
      <div>
        <h4 class="text-sm font-semibold">
          {{ tr('数据完整性检查', 'Data integrity checks') }}
        </h4>
        <p class="mt-1 text-xs leading-relaxed text-muted">
          {{ tr('核对图片索引与文件，检查并优化数据库。结果可在最近任务中查看。', 'Check image indexes and files, and check and optimize the database. Results appear in recent jobs.') }}
        </p>
      </div>
      <div class="flex flex-col gap-2 sm:flex-row sm:flex-wrap">
        <UButton
          type="button"
          color="neutral"
          icon="i-lucide-list-checks"
          variant="outline"
          size="sm"
          class="justify-center"
          :loading="operation === 'audit'"
          :disabled="disabled"
          :label="tr('检查图片一致性', 'Audit images')"
          data-testid="backup-audit"
          @click="emit('audit')"
        />
        <UButton
          type="button"
          color="neutral"
          icon="i-lucide-database"
          variant="outline"
          size="sm"
          class="justify-center"
          :loading="operation === 'database'"
          :disabled="disabled"
          :label="tr('检查数据库', 'Check database')"
          data-testid="backup-database-check"
          @click="emit('databaseCheck')"
        />
      </div>
    </div>
  </article>
</template>
