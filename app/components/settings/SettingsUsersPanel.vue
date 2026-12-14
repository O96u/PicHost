<script setup lang="ts">
interface Account {
  id: number
  username: string
  role: 'user' | 'admin'
  disabled: boolean
  quotaBytes: number
  imageBytes: number
  imageCount: number
  backendId: string
}
const { locale } = useI18n()
const toast = useToast()
const accounts = ref<Account[]>([])
const page = ref(1)
const pages = ref(1)
const busy = ref(false)
const open = ref(false)
const selected = ref<Account | null>(null)
const draft = reactive({ username: '', password: '', role: 'user', quota: 0, disabled: false, backendId: '' })
const defaultQuota = ref(0)
const backends = ref<Array<{ label: string, value: string }>>([])
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const { formatFileSize } = useFileSize()
async function load() {
  try {
    const data = await $fetch<{ items: Account[], totalPages: number, page: number }>('/api/admin/users', { query: { page: page.value, pageSize: 20 } })
    accounts.value = data.items
    pages.value = data.totalPages
    page.value = data.page
    const settings = await $fetch<{ defaultUserQuotaMiB?: number }>('/api/settings')
    defaultQuota.value = settings.defaultUserQuotaMiB ?? 0
    const storage = await $fetch<{ backends: Array<{ id: string, name: string, enabled: boolean }> }>('/api/admin/storage')
    backends.value = [{ label: tr('默认存储', 'Default storage'), value: '' }, ...storage.backends.filter(b => b.enabled).map(b => ({ label: b.name, value: b.id }))]
  } catch {
    toast.add({ title: tr('加载失败', 'Load failed'), color: 'error' })
  }
}
function edit(account: Account | null) {
  selected.value = account
  Object.assign(draft, { username: account?.username || '', password: '', role: account?.role || 'user', quota: account ? account.quotaBytes / 1048576 : defaultQuota.value, disabled: account?.disabled || false, backendId: account?.backendId || '' })
  open.value = true
}
async function save() {
  if (!Number.isFinite(draft.quota) || draft.quota < 0 || draft.quota > 1073741824) return
  busy.value = true
  try {
    const account = selected.value
    const body = { quotaBytes: Math.round(draft.quota * 1048576), backendId: draft.backendId, ...(!account || account.role !== draft.role ? { role: draft.role } : {}), ...(!account || account.disabled !== draft.disabled ? { disabled: draft.disabled } : {}), ...(draft.password ? { password: draft.password } : {}), ...(!account ? { username: draft.username } : {}) }
    await $fetch(account ? '/api/admin/users/' + account.id : '/api/admin/users', { method: account ? 'PATCH' : 'POST', body })
    open.value = false
    draft.password = ''
    await load()
  } catch {
    toast.add({ title: tr('保存失败，请检查权限或输入', 'Save failed; check permissions and input'), color: 'error' })
  } finally {
    busy.value = false
  }
}
async function remove(account: Account) {
  if (!window.confirm(tr('删除用户 ' + account.username + '？', 'Delete user ' + account.username + '?'))) return
  busy.value = true
  try {
    await $fetch('/api/admin/users/' + account.id, { method: 'DELETE' })
    await load()
  } catch {
    toast.add({ title: tr('无法删除仍拥有图片或当前登录的账号', 'Cannot delete current account or account owning images'), color: 'error' })
  } finally {
    busy.value = false
  }
}
async function movePage(delta: number) {
  page.value += delta
  await load()
}
onMounted(load)
</script>

<template>
  <section class="space-y-4">
    <UButton
      icon="i-lucide-plus"
      :label="tr('创建用户', 'Create user')"
      @click="edit(null)"
    />
    <div class="divide-y divide-default rounded-xl border border-default">
      <div
        v-for="account in accounts"
        :key="account.id"
        class="flex flex-wrap items-center gap-3 p-3"
      >
        <div class="min-w-0 flex-1">
          <p
            class="font-medium"
          >
            {{ account.username }} · {{ account.role }}
          </p>
          <p
            class="text-xs text-muted"
          >
            {{ formatFileSize(account.imageBytes) }} / {{ account.quotaBytes ? formatFileSize(account.quotaBytes) : tr('不限', 'Unlimited') }} · {{ account.imageCount }} {{ tr('张', 'images') }}
          </p>
        </div>
        <UBadge
          :color="account.disabled ? 'neutral' : 'success'"
          variant="subtle"
        >
          {{ account.disabled ? tr('禁用', 'Disabled') : tr('正常', 'Active') }}
        </UBadge>
        <UButton
          size="xs"
          variant="ghost"
          icon="i-lucide-pencil"
          :disabled="busy"
          @click="edit(account)"
        />
        <UButton
          size="xs"
          variant="ghost"
          color="error"
          icon="i-lucide-trash-2"
          :disabled="busy || account.imageCount > 0"
          @click="remove(account)"
        />
      </div>
    </div>
    <div class="flex items-center justify-between">
      <UButton
        size="xs"
        :disabled="page <= 1"
        @click="movePage(-1)"
      >
        ‹
      </UButton>
      <span>{{ page }} / {{ pages }}</span>
      <UButton
        size="xs"
        :disabled="page >= pages"
        @click="movePage(1)"
      >
        ›
      </UButton>
    </div>
    <UModal
      v-model:open="open"
      :title="selected ? tr('编辑用户', 'Edit user') : tr('创建用户', 'Create user')"
    >
      <template #body>
        <div class="space-y-3">
          <UFormField :label="tr('用户名', 'Username')">
            <UInput
              v-model="draft.username"
              :disabled="!!selected"
              class="w-full"
            />
          </UFormField>
          <UFormField :label="selected ? tr('新密码（留空不修改）', 'New password (optional)') : tr('密码', 'Password')">
            <UInput
              v-model="draft.password"
              type="password"
              autocomplete="new-password"
              class="w-full"
            />
          </UFormField>
          <UFormField :label="tr('角色', 'Role')">
            <USelect
              v-model="draft.role"
              :items="['user', 'admin']"
              class="w-full"
            />
          </UFormField>
          <UFormField :label="tr('配额 MiB（0 不限制）', 'Quota MiB (0 unlimited)')">
            <UInput
              v-model.number="draft.quota"
              type="number"
              min="0"
              class="w-full"
            />
          </UFormField>
          <UFormField :label="tr('绑定存储', 'Storage binding')">
            <USelect
              v-model="draft.backendId"
              :items="backends"
              class="w-full"
            />
          </UFormField>
          <UCheckbox
            v-model="draft.disabled"
            :label="tr('禁用账号', 'Disable account')"
          />
        </div>
      </template>
      <template #footer>
        <UButton
          :loading="busy"
          :label="tr('保存', 'Save')"
          @click="save"
        />
      </template>
    </UModal>
  </section>
</template>
