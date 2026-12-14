<script setup lang="ts">
import type { BackupJobItem, SyncDraft } from '~/types/backup'
import type { StorageBackendItem } from '~/types/storage'

const props = defineProps<{
  backends: StorageBackendItem[]
}>()

const { t, locale } = useI18n()
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const sitePassword = ref('')
const sitePackage = ref('')
const remoteBackend = ref('')
const advancedBusy = ref(false)
const report = ref('')
const reportOpen = ref(false)
const encryptedPackages = computed(() => packages.value.filter(p => p.name.endsWith('.age')).map(p => ({ label: p.name, value: p.name })))
async function advancedJob(path: string, body: Record<string, unknown> = {}) {
  advancedBusy.value = true
  try {
    await $fetch(path, { method: 'POST', body })
    await loadJobs({ page: 1 })
    startPolling()
  } catch {
    toast.add({ title: tr('任务启动失败', 'Job failed to start'), color: 'error' })
  } finally {
    advancedBusy.value = false
  }
}
async function exportSite() {
  const password = sitePassword.value
  sitePassword.value = ''
  await advancedJob('/api/admin/backup/site-export', { password })
}
async function previewSite() {
  advancedBusy.value = true
  try {
    const result = await $fetch('/api/admin/backup/site-preview', { method: 'POST', body: { archiveName: sitePackage.value, password: sitePassword.value } })
    report.value = JSON.stringify(result, null, 2)
    reportOpen.value = true
  } catch {
    toast.add({ title: tr('验证失败', 'Validation failed'), color: 'error' })
  } finally {
    sitePassword.value = ''
    advancedBusy.value = false
  }
}
const toast = useToast()
const {
  jobs,
  jobsPage,
  jobsPageSize,
  jobsTotal,
  jobsTotalPages,
  jobsLoading,
  estimate,
  packages,
  loadingEstimate,
  polling,
  hasActiveJob,
  getActiveJob,
  loadJobs,
  setJobsPage,
  setJobsPageSize,
  loadEstimate,
  startPolling,
  createExport,
  previewRestore,
  confirmRestore,
  previewSync,
  startSync,
  retryJob,
  cancelJob,
  downloadUrl,
  restoreWatchSession,
  pollWatchedJob
} = useBackup()

const syncDraft = ref<SyncDraft | null>(null)
const syncCardRef = ref<{ applyDraft: (draft: SyncDraft) => void } | null>(null)
const panelRef = ref<HTMLElement | null>(null)
const syncHighlighted = ref(false)

const activeJob = computed(() => getActiveJob())
const exportBusy = computed(() => activeJob.value?.type === 'full_export')
const restoreBusy = computed(() => activeJob.value?.type === 'full_restore')
const syncBusy = computed(() => activeJob.value?.type === 'backend_sync')
const anyJobBusy = computed(() => Boolean(activeJob.value))

onMounted(async () => {
  restoreWatchSession()
  try {
    await Promise.all([loadJobs(), loadEstimate()])
  } catch {
    await pollWatchedJob().catch(() => {})
  }
  if (!hasActiveJob()) {
    await pollWatchedJob().catch(() => {})
  }
  if (hasActiveJob()) {
    startPolling()
  }
})

function applySyncDraft(draft: SyncDraft) {
  syncDraft.value = draft
  syncCardRef.value?.applyDraft(draft)
  syncHighlighted.value = true
  window.setTimeout(() => {
    syncHighlighted.value = false
  }, 2500)
  nextTick(() => {
    panelRef.value?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  })
  toast.add({ title: t('storage.backup.syncDraftApplied'), color: 'info' })
}

defineExpose({ applySyncDraft })

async function onExport() {
  await createExport()
}

async function onRestore(input: {
  file?: File
  archiveName?: string
  conflictMode: 'skip' | 'overwrite'
}) {
  await confirmRestore(input)
}

async function onCancel(jobId: string) {
  await cancelJob(jobId)
}

async function onSync(body: {
  fromBackendId: string
  toBackendId: string
  deleteSource: boolean
  setDefault: boolean
}) {
  await startSync(body)
}

function onDownload(jobId: string) {
  window.open(downloadUrl(jobId), '_blank')
}

async function onRetry(jobId: string) {
  await retryJob(jobId)
}

async function onViewJob(job: BackupJobItem) {
  if (job.type !== 'full_restore') {
    try {
      const result = await $fetch(`/api/admin/backup/jobs/${job.id}/report`)
      report.value = JSON.stringify(result, null, 2)
      reportOpen.value = true
    } catch {
      toast.add({ title: tr('报告不可用', 'Report unavailable'), color: 'error' })
    }
    return
  }
  toast.add({
    title: t('storage.backup.jobTypeRestore'),
    description: job.message,
    color: 'info'
  })
}
</script>

<template>
  <section
    ref="panelRef"
    class="scroll-mt-20 space-y-4 border-t border-default pt-5"
  >
    <header>
      <h2 class="text-base font-semibold">
        {{ t('storage.backup.sectionTitle') }}
      </h2>
      <p class="mt-1 text-sm text-muted">
        {{ t('storage.backup.sectionSubtitle') }}
      </p>
    </header>

    <div class="grid grid-cols-1 items-stretch gap-4 xl:grid-cols-3">
      <StorageBackupExportCard
        class="h-full"
        :estimate="estimate"
        :loading="loadingEstimate"
        :busy="exportBusy"
        :active-job="exportBusy ? activeJob : null"
        :disabled="anyJobBusy && !exportBusy"
        @export="onExport"
      />
      <StorageBackupRestoreCard
        class="h-full"
        :packages="packages.filter(p => !p.name.endsWith('.age'))"
        :image-only="estimate?.scope === 'images-and-index'"
        :busy="anyJobBusy"
        :restore-busy="restoreBusy"
        :active-job="restoreBusy ? activeJob : null"
        :disabled="anyJobBusy && !restoreBusy"
        :preview-restore="previewRestore"
        @restore="onRestore"
      />
      <StorageBackendSyncCard
        ref="syncCardRef"
        class="h-full"
        :backends="props.backends"
        :sync-draft="syncDraft"
        :highlighted="syncHighlighted"
        :busy="syncBusy"
        :active-job="syncBusy ? activeJob : null"
        :disabled="anyJobBusy && !syncBusy"
        :preview-sync="previewSync"
        @sync="onSync"
      />
    </div>

    <section
      v-if="estimate?.scope === 'images-and-index'"
      class="space-y-4 rounded-xl border border-default p-4"
    >
      <h3
        class="font-semibold"
      >
        {{ tr('加密整站备份与数据检查', 'Encrypted site backup and data checks') }}
      </h3>
      <p
        class="text-xs text-muted"
      >
        {{ tr('包含账户、配置、密钥及回收站。密码不会保存；恢复需使用离线 restore-site 命令，新目录不得存在。', 'Includes accounts, settings, keys and trash. Password is not stored; restore offline with restore-site into a new directory.') }}
      </p>
      <div class="flex flex-wrap items-end gap-2">
        <UInput
          v-model="sitePassword"
          type="password"
          autocomplete="new-password"
          :placeholder="tr('备份密码（至少12字节）', 'Backup password (12+ bytes)')"
        />
        <UButton
          :disabled="anyJobBusy || advancedBusy || sitePassword.length < 12"
          :label="tr('加密备份', 'Encrypted backup')"
          @click="exportSite"
        />
      </div>
      <div class="flex flex-wrap items-end gap-2">
        <USelect
          v-model="sitePackage"
          :items="encryptedPackages"
          :placeholder="tr('选择加密备份', 'Select encrypted backup')"
          class="max-w-full"
        />
        <UButton
          variant="outline"
          :disabled="anyJobBusy || advancedBusy || !sitePackage || !sitePassword"
          :label="tr('验证备份', 'Verify backup')"
          @click="previewSite"
        />
        <USelect
          v-model="remoteBackend"
          :items="backends.filter(b => b.type === 's3' && b.enabled).map(b => ({ label: b.name, value: b.id }))"
          :placeholder="tr('目标 S3', 'Target S3')"
        />
        <UButton
          variant="outline"
          :disabled="anyJobBusy || advancedBusy || !sitePackage || !remoteBackend"
          :label="tr('复制到 S3', 'Copy to S3')"
          @click="advancedJob('/api/admin/backup/remote-copy', { archiveName: sitePackage, backendId: remoteBackend })"
        />
      </div>
      <div class="flex flex-wrap gap-2">
        <UButton
          variant="outline"
          :disabled="anyJobBusy || advancedBusy"
          :label="tr('检查图片一致性', 'Audit images')"
          @click="advancedJob('/api/admin/storage/audit')"
        />
        <UButton
          variant="outline"
          :disabled="anyJobBusy || advancedBusy"
          :label="tr('检查数据库', 'Check database')"
          @click="advancedJob('/api/admin/backup/database-check', { optimize: true })"
        />
      </div>
      <UModal
        v-model:open="reportOpen"
        :title="tr('检测报告', 'Report')"
      >
        <template #body>
          <pre
            class="max-h-96 overflow-auto whitespace-pre-wrap break-all text-xs"
          >
            {{ report }}
          </pre>
        </template>
      </UModal>
    </section>
    <StorageBackupJobTable
      :jobs="jobs"
      :polling="polling"
      :page="jobsPage"
      :total-pages="jobsTotalPages"
      :total="jobsTotal"
      :page-size="jobsPageSize"
      :loading="jobsLoading"
      @update:page="setJobsPage"
      @update:page-size="setJobsPageSize"
      @download="onDownload"
      @retry="onRetry"
      @cancel="onCancel"
      @view="onViewJob"
    />
  </section>
</template>
