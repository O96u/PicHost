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
const advancedOperation = ref<'export' | 'verify' | 'copy' | 'audit' | 'database' | null>(null)
const advancedBusy = computed(() => advancedOperation.value !== null)
const passwordBytes = computed(() => new TextEncoder().encode(sitePassword.value).length)
const validPassword = computed(() => passwordBytes.value >= 12 && passwordBytes.value <= 256)
const remoteOptions = computed(() => props.backends.filter(b => b.type === 's3' && b.enabled).map(b => ({ label: b.name, value: b.id })))
const report = ref('')
const reportOpen = ref(false)
const packageDeleting = ref(false)
const sortedPackages = computed(() => [...packages.value].sort((a, b) => b.modifiedAt.localeCompare(a.modifiedAt)))
const visiblePackages = ref(10)
const { formatFileSize } = useFileSize()

async function deletePackage(name: string) {
  if (advancedDisabled.value || packageDeleting.value || !window.confirm(tr('永久删除此备份文件？任务历史不会删除。', 'Permanently delete this backup file? Job history is retained.'))) return
  packageDeleting.value = true
  try {
    await $fetch('/api/admin/backup/packages/' + encodeURIComponent(name), { method: 'DELETE' })
    await Promise.all([loadEstimate(), loadJobs()])
  } catch {
    toast.add({ title: tr('删除备份失败', 'Failed to delete backup'), color: 'error' })
  } finally {
    packageDeleting.value = false
  }
}
const encryptedPackages = computed(() => packages.value.filter(p => p.name.endsWith('.age')).map(p => ({ label: p.name, value: p.name })))
async function advancedJob(path: string, body: Record<string, unknown>, operation: 'export' | 'copy' | 'audit' | 'database') {
  if (advancedDisabled.value) return
  advancedOperation.value = operation
  try {
    await $fetch(path, { method: 'POST', body })
    await loadJobs({ page: 1 })
    startPolling()
  } catch {
    toast.add({ title: tr('任务启动失败', 'Job failed to start'), color: 'error' })
  } finally {
    advancedOperation.value = null
  }
}
async function exportSite() {
  if (advancedDisabled.value || !validPassword.value) return
  const password = sitePassword.value
  sitePassword.value = ''
  await advancedJob('/api/admin/backup/site-export', { password }, 'export')
}
async function previewSite() {
  if (advancedDisabled.value || !validPassword.value || !sitePackage.value) return
  advancedOperation.value = 'verify'
  try {
    const result = await $fetch('/api/admin/backup/site-preview', { method: 'POST', body: { archiveName: sitePackage.value, password: sitePassword.value } })
    report.value = JSON.stringify(result, null, 2)
    reportOpen.value = true
  } catch {
    toast.add({ title: tr('验证失败', 'Validation failed'), color: 'error' })
  } finally {
    sitePassword.value = ''
    advancedOperation.value = null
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
  downloadUrl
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
const advancedDisabled = computed(() => anyJobBusy.value || advancedBusy.value || jobsLoading.value || packageDeleting.value)

watch(encryptedPackages, (items) => {
  if (!items.some(item => item.value === sitePackage.value)) sitePackage.value = ''
})
watch(remoteOptions, (items) => {
  if (!items.some(item => item.value === remoteBackend.value)) remoteBackend.value = ''
})

async function copySite() {
  if (!encryptedPackages.value.some(item => item.value === sitePackage.value) || !remoteOptions.value.some(item => item.value === remoteBackend.value)) return
  await advancedJob('/api/admin/backup/remote-copy', { archiveName: sitePackage.value, backendId: remoteBackend.value }, 'copy')
}

onMounted(async () => {
  try {
    await Promise.all([loadJobs(), loadEstimate()])
  } catch {
    toast.add({ title: tr('任务加载失败', 'Failed to load jobs'), color: 'error' })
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
  if (advancedBusy.value || packageDeleting.value || anyJobBusy.value) return
  await createExport()
}

async function onRestore(input: {
  file?: File
  archiveName?: string
  conflictMode: 'skip' | 'overwrite'
}) {
  if (advancedBusy.value) return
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
  if (advancedBusy.value) return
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
    class="min-w-0 scroll-mt-20 space-y-5 border-t border-default pt-5"
  >
    <header>
      <h2 class="text-base font-semibold">
        {{ t('storage.backup.sectionTitle') }}
      </h2>
      <p class="mt-1 text-sm text-muted">
        {{ t('storage.backup.sectionSubtitle') }}
      </p>
    </header>

    <div class="grid min-w-0 grid-cols-1 items-stretch gap-4 xl:grid-cols-3">
      <StorageBackupExportCard
        class="h-full"
        :estimate="estimate"
        :loading="loadingEstimate"
        :busy="exportBusy"
        :active-job="exportBusy ? activeJob : null"
        :disabled="advancedBusy || (anyJobBusy && !exportBusy)"
        @export="onExport"
      />
      <StorageBackupRestoreCard
        class="h-full"
        :packages="packages.filter(p => !p.name.endsWith('.age'))"
        :image-only="estimate?.scope === 'images-and-index'"
        :busy="anyJobBusy"
        :restore-busy="restoreBusy"
        :active-job="restoreBusy ? activeJob : null"
        :disabled="advancedBusy || (anyJobBusy && !restoreBusy)"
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
        :disabled="advancedBusy || (anyJobBusy && !syncBusy)"
        :preview-sync="previewSync"
        @sync="onSync"
      />
    </div>

    <section
      v-if="estimate?.scope === 'images-and-index'"
      class="min-w-0 space-y-4"
      data-testid="advanced-backup"
    >
      <header>
        <h2 class="text-base font-semibold">
          {{ tr('加密备份与数据检查', 'Encrypted backups & data checks') }}
        </h2>
        <p class="mt-1 text-sm text-muted">
          {{ tr('整站数据保护、远程备份及完整性检查', 'Site protection, remote backups and integrity checks') }}
        </p>
      </header>
      <div class="grid min-w-0 grid-cols-1 items-stretch gap-4 lg:grid-cols-2">
        <StorageEncryptedBackupCard
          v-model:password="sitePassword"
          v-model:archive-name="sitePackage"
          :packages="encryptedPackages"
          :disabled="advancedDisabled"
          :operation="advancedOperation"
          @export="exportSite"
          @verify="previewSite"
        />
        <StorageRemoteBackupCheckCard
          v-model:backend-id="remoteBackend"
          :archive-name="sitePackage"
          :options="remoteOptions"
          :disabled="advancedDisabled"
          :operation="advancedOperation"
          @copy="copySite"
          @audit="advancedJob('/api/admin/storage/audit', {}, 'audit')"
          @database-check="advancedJob('/api/admin/backup/database-check', { optimize: true }, 'database')"
        />
      </div>
    </section>
    <section class="min-w-0 space-y-3 rounded-xl border border-default bg-elevated p-4 sm:p-5">
      <header class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-base font-semibold">
            {{ tr('备份文件', 'Backup files') }}
          </h2>
          <p class="text-xs text-muted">
            {{ tr('单次备份最多 10 万张、20 GiB；整站元数据上限 64 MiB。任务期间写入可能暂停。', 'Up to 100,000 images / 20 GiB per backup; full-site metadata up to 64 MiB. Writes may pause during jobs.') }}
          </p>
        </div>
        <UButton
          color="neutral"
          variant="outline"
          icon="i-lucide-refresh-cw"
          :loading="loadingEstimate"
          :label="tr('刷新', 'Refresh')"
          @click="loadEstimate()"
        />
      </header>
      <p
        v-if="!sortedPackages.length"
        class="py-3 text-sm text-muted"
      >
        {{ tr('暂无备份文件。', 'No backup files.') }}
      </p>
      <div
        v-for="pkg in sortedPackages.slice(0, visiblePackages)"
        :key="pkg.name"
        class="flex min-w-0 flex-wrap items-center gap-3 border-t border-default pt-3"
      >
        <UIcon
          :name="pkg.name.endsWith('.age') ? 'i-lucide-lock' : 'i-lucide-archive'"
          class="size-5 shrink-0 text-muted"
        />
        <div class="min-w-0 flex-1">
          <p class="break-all text-sm font-medium">
            {{ pkg.name }}
          </p>
          <p class="text-xs text-muted">
            {{ formatFileSize(pkg.bytes) }} · {{ new Date(pkg.modifiedAt).toLocaleString(locale) }}
          </p>
        </div>
        <div class="flex flex-wrap gap-2">
          <UButton
            :to="'/api/admin/backup/packages/' + encodeURIComponent(pkg.name)"
            external
            color="neutral"
            variant="outline"
            icon="i-lucide-download"
            :label="tr('下载', 'Download')"
          />
          <UButton
            color="error"
            variant="ghost"
            icon="i-lucide-trash-2"
            :disabled="advancedDisabled"
            :label="tr('删除', 'Delete')"
            @click="deletePackage(pkg.name)"
          />
        </div>
      </div>
      <UButton
        v-if="visiblePackages < sortedPackages.length"
        color="neutral"
        variant="outline"
        :label="tr('加载更多', 'Load more')"
        @click="visiblePackages += 10"
      />
    </section>
    <UModal
      v-model:open="reportOpen"
      :title="tr('检测报告', 'Report')"
    >
      <template #body>
        <pre class="max-h-96 overflow-auto whitespace-pre-wrap break-all text-xs">{{ report }}</pre>
      </template>
    </UModal>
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
