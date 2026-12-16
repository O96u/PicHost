<script setup lang="ts">
interface CleanupTask {
  key: string
  backendName: string
  type: string
  attempts: number
  nextAt: number
  blocked: boolean
  reason: string
  messageId?: number
}

const { locale } = useI18n()
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const toast = useToast()
const items = ref<CleanupTask[]>([])
const total = ref(0)
const page = ref(1)
const loading = ref(false)
const failed = ref(false)
const busy = ref('')
const selected = ref<CleanupTask | null>(null)
const action = ref<'retry' | 'acknowledge'>('retry')
const open = ref(false)

async function load(target = page.value) {
  if (loading.value) return
  loading.value = true
  failed.value = false
  try {
    const result = await $fetch<{ items: CleanupTask[], total: number, page: number }>('/api/admin/storage/cleanup', {
      credentials: 'include',
      query: { page: target }
    })
    items.value = result.items
    total.value = result.total
    page.value = result.page
  } catch {
    failed.value = true
    toast.add({ title: tr('无法加载远端清理任务', 'Could not load remote cleanup tasks'), color: 'error' })
  } finally {
    loading.value = false
  }
}

function request(item: CleanupTask, type: 'retry' | 'acknowledge') {
  selected.value = item
  action.value = type
  open.value = true
}

async function confirm() {
  if (!selected.value || busy.value) return
  busy.value = selected.value.key
  try {
    const result = await $fetch<{ success: boolean }>('/api/admin/storage/cleanup', {
      method: 'PATCH',
      credentials: 'include',
      body: { key: selected.value.key, action: action.value, confirm: true }
    })
    toast.add({
      title: result.success ? tr('操作完成', 'Completed') : tr('远端清理仍未完成', 'Remote cleanup still pending'),
      color: result.success ? 'success' : 'warning'
    })
    open.value = false
    await load(items.value.length === 1 && page.value > 1 && result.success ? page.value - 1 : page.value)
  } catch {
    toast.add({ title: tr('操作失败，请检查权限及运行日志', 'Action failed; check permissions and runtime logs'), color: 'error' })
  } finally {
    busy.value = ''
  }
}

onMounted(() => load())
</script>

<template>
  <section class="space-y-4 rounded-xl border border-default bg-elevated p-4 sm:p-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-sm font-semibold">
          {{ tr('远端清理任务', 'Remote cleanup tasks') }}
        </h2>
        <p class="mt-1 text-xs text-muted">
          {{ tr('图库记录已移除，但远端文件可能仍存在。仅在确认手动清理后标记完成。', 'Gallery records were removed, but remote files may remain. Acknowledge only after manual cleanup.') }}
        </p>
      </div>
      <UButton
        icon="i-lucide-refresh-cw"
        size="sm"
        color="neutral"
        variant="outline"
        :loading="loading"
        :disabled="!!busy"
        :label="tr('刷新', 'Refresh')"
        @click="load()"
      />
    </div>
    <p v-if="failed" class="text-sm text-error">
      {{ tr('加载失败，请重试。', 'Loading failed. Please retry.') }}
    </p>
    <p v-else-if="!loading && !total" class="text-sm text-muted">
      {{ tr('暂无待清理任务', 'No pending cleanup tasks') }}
    </p>
    <div v-else class="space-y-2">
      <div
        v-for="item in items"
        :key="item.key"
        class="space-y-2 rounded-lg border border-default bg-default p-3"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-sm font-medium">{{ item.backendName }}</span>
          <UBadge
            :color="item.blocked ? 'error' : 'warning'"
            variant="subtle"
          >
            {{ item.blocked ? tr('需要人工处理', 'Manual action required') : tr('等待清理', 'Pending cleanup') }}
          </UBadge>
        </div>
        <p class="break-all font-mono text-xs text-muted">
          {{ item.key }}
        </p>
        <p v-if="item.messageId" class="text-xs text-muted">
          Telegram Message ID: {{ item.messageId }}
        </p>
        <p class="text-xs text-muted">
          {{ item.reason || tr('等待首次尝试', 'Awaiting first attempt') }} · {{ tr('尝试次数', 'Attempts') }}: {{ item.attempts }}
        </p>
        <p v-if="!item.blocked && item.nextAt" class="text-xs text-muted">
          {{ tr('下次可重试时间', 'Next retry eligible') }}: {{ new Date(item.nextAt * 1000).toLocaleString(locale) }}
        </p>
        <div class="flex flex-wrap justify-end gap-2">
          <UButton
            size="xs"
            color="neutral"
            variant="outline"
            :disabled="!!busy"
            :label="tr('手动重试', 'Retry')"
            @click="request(item, 'retry')"
          />
          <UButton
            size="xs"
            color="warning"
            variant="outline"
            :disabled="!!busy"
            :label="tr('确认已手动清理', 'Acknowledge manual cleanup')"
            @click="request(item, 'acknowledge')"
          />
        </div>
      </div>
      <div v-if="total > 20" class="flex items-center justify-between gap-2">
        <UButton size="xs" color="neutral" variant="outline" :disabled="page <= 1 || loading || !!busy" :label="tr('上一页', 'Previous')" @click="load(page - 1)" />
        <span class="text-xs text-muted">{{ page }} / {{ Math.ceil(total / 20) }}</span>
        <UButton size="xs" color="neutral" variant="outline" :disabled="page * 20 >= total || loading || !!busy" :label="tr('下一页', 'Next')" @click="load(page + 1)" />
      </div>
    </div>
    <UModal v-model:open="open" :title="tr('确认清理操作', 'Confirm cleanup action')">
      <template #body>
        <p class="text-sm text-muted">
          {{ action === 'retry' ? tr('再次请求删除指定远端文件？', 'Retry deletion of the specified remote file?') : tr('请确认已在远端手动删除文件。此操作只移除任务记录，不会删除远端文件。', 'Confirm the remote file was manually deleted. This only removes the task record, not the remote file.') }}
        </p>
      </template>
      <template #footer>
        <UButton color="neutral" variant="outline" :disabled="!!busy" :label="tr('取消', 'Cancel')" @click="open = false" />
        <UButton :loading="!!busy" :label="tr('确认', 'Confirm')" @click="confirm" />
      </template>
    </UModal>
  </section>
</template>
