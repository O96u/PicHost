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
const { user } = useAuth()
const loading = ref(true)
const showPassword = ref(false)
const ownAccount = computed(() => selected.value?.id === user.value?.id && selected.value !== null)
const accounts = ref<Account[]>([])
const page = ref(1)
const pages = ref(1)
const total = ref(0)
const pageSize = ref(20)
const busy = ref(false)
const open = ref(false)
const selected = ref<Account | null>(null)
const DEFAULT_BACKEND = '__default__'
const draft = reactive({ username: '', password: '', role: 'user', quota: 0, disabled: false, backendId: DEFAULT_BACKEND })
const defaultQuota = ref(0)
const quotaDraft = ref(0)
const savingQuota = ref(false)
const backends = ref<Array<{ label: string, value: string }>>([])
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const { formatFileSize } = useFileSize()
async function load() {
  loading.value = true
  try {
    const data = await $fetch<{ items: Account[], totalPages: number, page: number, total: number, pageSize: number }>('/api/admin/users', { query: { page: page.value, pageSize: pageSize.value } })
    accounts.value = data.items
    pages.value = data.totalPages
    total.value = data.total
    pageSize.value = data.pageSize
    page.value = data.page
    const settings = await $fetch<{ defaultUserQuotaMiB?: number }>('/api/settings')
    defaultQuota.value = settings.defaultUserQuotaMiB ?? 0
    quotaDraft.value = defaultQuota.value
    const storage = await $fetch<{ backends: Array<{ id: string, name: string, enabled: boolean }> }>('/api/admin/storage')
    backends.value = [{ label: tr('默认存储', 'Default storage'), value: DEFAULT_BACKEND }, ...storage.backends.filter(b => b.enabled).map(b => ({ label: b.name, value: b.id }))]
  } catch {
    toast.add({ title: tr('加载失败', 'Load failed'), color: 'error' })
  } finally {
    loading.value = false
  }
}
async function saveDefaultQuota() {
  if (!Number.isInteger(quotaDraft.value) || quotaDraft.value < 0 || quotaDraft.value > 1048576) return
  savingQuota.value = true
  try {
    await $fetch('/api/settings', { method: 'PATCH', body: { defaultUserQuotaMiB: quotaDraft.value } })
    defaultQuota.value = quotaDraft.value
    toast.add({ title: tr('默认配额已保存', 'Default quota saved'), color: 'success' })
  } catch {
    toast.add({ title: tr('保存失败', 'Save failed'), color: 'error' })
  } finally {
    savingQuota.value = false
  }
}
function edit(account: Account | null) {
  selected.value = account
  showPassword.value = false
  Object.assign(draft, { username: account?.username || '', password: '', role: account?.role || 'user', quota: account ? account.quotaBytes / 1048576 : defaultQuota.value, disabled: account?.disabled || false, backendId: account?.backendId || DEFAULT_BACKEND })
  open.value = true
}
async function save() {
  if ((!selected.value && !/^[a-zA-Z0-9_]{3,32}$/.test(draft.username.trim())) || ((!selected.value || draft.password) && (new TextEncoder().encode(draft.password).length < 8 || new TextEncoder().encode(draft.password).length > 256)) || !Number.isFinite(draft.quota) || draft.quota < 0 || draft.quota > 1073741824) {
    toast.add({ title: tr('请检查用户名、密码及配额', 'Check username, password and quota'), color: 'warning' })
    return
  }
  if (busy.value) return
  busy.value = true
  try {
    const account = selected.value
    const body = { quotaBytes: Math.round(draft.quota * 1048576), backendId: draft.backendId === DEFAULT_BACKEND ? '' : draft.backendId, ...(!account || account.role !== draft.role ? { role: draft.role } : {}), ...(!account || account.disabled !== draft.disabled ? { disabled: draft.disabled } : {}), ...(draft.password ? { password: draft.password } : {}), ...(!account ? { username: draft.username.trim() } : {}) }
    await $fetch(account ? '/api/admin/users/' + account.id : '/api/admin/users', { method: account ? 'PATCH' : 'POST', body })
    open.value = false
    draft.password = ''
    toast.add({ title: tr('保存成功', 'Saved'), color: 'success' })
    await load()
  } catch {
    toast.add({ title: tr('保存失败，请检查权限或输入', 'Save failed; check permissions and input'), color: 'error' })
  } finally {
    busy.value = false
  }
}
const removeTarget = ref<Account | null>(null)
const removeOpen = ref(false)
function remove(account: Account) {
  if (account.id === user.value?.id || account.imageCount > 0) return
  removeTarget.value = account
  removeOpen.value = true
}
async function confirmRemove() {
  const account = removeTarget.value
  if (!account || busy.value || account.id === user.value?.id || account.imageCount > 0) return
  busy.value = true
  try {
    await $fetch('/api/admin/users/' + account.id, { method: 'DELETE' })
    removeOpen.value = false
    removeTarget.value = null
    await load()
  } catch {
    toast.add({ title: tr('无法删除仍拥有图片或当前登录的账号', 'Cannot delete current account or account owning images'), color: 'error' })
  } finally {
    busy.value = false
  }
}
async function movePage(target: number) {
  if (loading.value || busy.value) return
  page.value = target
  await load()
}
async function changePageSize(size: number) {
  if (loading.value || busy.value) return
  pageSize.value = size
  page.value = 1
  await load()
}
onMounted(load)
</script>

<template>
  <section class="space-y-4">
    <section
      class="flex flex-col gap-3 rounded-xl border border-default p-4 sm:flex-row sm:items-center sm:justify-between"
      data-testid="settings-section"
    >
      <div class="min-w-0">
        <p class="text-sm font-medium">
          {{ tr('新用户默认配额', 'New user default quota') }}
        </p>
        <p class="mt-1 text-xs text-muted">
          {{ tr('仅适用于新建账号，0 表示不限。', 'Applies to new accounts only. 0 means unlimited.') }}
        </p>
      </div>
      <div class="flex min-w-0 flex-wrap items-center gap-3 sm:shrink-0">
        <div class="flex min-w-0 flex-1 items-center gap-2 sm:flex-none">
          <UInput
            v-model.number="quotaDraft"
            type="number"
            size="sm"
            :min="0"
            :max="1048576"
            :disabled="loading || savingQuota"
            :aria-label="tr('新用户默认配额（MiB）', 'New user default quota (MiB)')"
            class="w-28 tabular-nums"
            data-testid="default-user-quota"
          />
          <span class="text-xs text-muted">MiB</span>
        </div>
        <UButton
          color="neutral"
          variant="outline"
          size="sm"
          class="shrink-0"
          :loading="savingQuota"
          :disabled="loading || savingQuota || quotaDraft === defaultQuota || !Number.isInteger(quotaDraft) || quotaDraft < 0 || quotaDraft > 1048576"
          :label="tr('保存默认配额', 'Save default quota')"
          data-testid="default-user-quota-save"
          @click="saveDefaultQuota"
        />
      </div>
    </section>
    <div class="flex flex-wrap items-center justify-between gap-3">
      <p class="text-sm text-muted">
        {{ tr('管理账号、角色、存储配额和访问权限。', 'Manage accounts, roles, storage quotas and access.') }}
      </p>
      <UButton
        icon="i-lucide-user-plus"
        :label="tr('创建用户', 'Create user')"
        :disabled="loading || busy"
        @click="edit(null)"
      />
    </div>
    <div class="overflow-hidden rounded-xl border border-default">
      <div class="hidden grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_minmax(0,1fr)_auto] items-center gap-4 bg-elevated px-4 py-3 text-xs font-medium text-muted lg:grid">
        <span>{{ tr('账号 / 角色', 'Account / role') }}</span>
        <span>{{ tr('图片与配额', 'Images & quota') }}</span>
        <span>{{ tr('存储 / 状态', 'Storage / status') }}</span>
        <span>{{ tr('操作', 'Actions') }}</span>
      </div>
      <p
        v-if="loading"
        class="p-8 text-center text-sm text-muted"
      >
        {{ tr('正在加载用户…', 'Loading users…') }}
      </p>
      <p
        v-else-if="!accounts.length"
        class="p-8 text-center text-sm text-muted"
      >
        {{ tr('暂无用户', 'No users') }}
      </p>
      <div
        v-for="account in accounts"
        :key="account.id"
        class="grid grid-cols-1 items-center gap-3 border-t border-default p-4 sm:grid-cols-2 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_minmax(0,1fr)_auto] lg:gap-4"
      >
        <div class="flex min-w-0 items-center gap-3">
          <span class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
            <UIcon
              :name="account.role === 'admin' ? 'i-lucide-shield-check' : 'i-lucide-user'"
              class="size-5"
            />
          </span>
          <div class="min-w-0">
            <p class="truncate font-semibold">
              {{ account.username }}
            </p>
            <p class="text-xs text-muted">
              {{ account.role === 'admin' ? tr('管理员', 'Administrator') : tr('普通用户', 'User') }}
              {{ account.id === user?.id ? tr(' · 当前账号', ' · You') : '' }}
            </p>
          </div>
        </div>
        <div class="min-w-0 space-y-1">
          <p class="text-sm font-medium tabular-nums">
            {{ formatFileSize(account.imageBytes) }} / {{ account.quotaBytes ? formatFileSize(account.quotaBytes) : tr('不限', 'Unlimited') }}
          </p>
          <p class="text-xs text-muted">
            {{ account.imageCount }} {{ tr('张图片', 'images') }}
          </p>
          <div
            v-if="account.quotaBytes > 0"
            class="h-1 overflow-hidden rounded-full bg-muted"
          >
            <div
              class="h-full rounded-full"
              :class="account.imageBytes > account.quotaBytes ? 'bg-error' : 'bg-primary'"
              :style="{ width: Math.min(100, account.imageBytes / account.quotaBytes * 100) + '%' }"
            />
          </div>
        </div>
        <div class="flex min-w-0 flex-wrap items-center gap-2">
          <span class="truncate text-xs text-muted">{{ backends.find(b => b.value === account.backendId)?.label || account.backendId || tr('默认存储', 'Default storage') }}</span>
          <UBadge
            :color="account.disabled ? 'neutral' : 'success'"
            variant="subtle"
          >
            {{ account.disabled ? tr('已禁用', 'Disabled') : tr('正常', 'Active') }}
          </UBadge>
        </div>
        <div class="flex items-center justify-end gap-1">
          <UButton
            size="sm"
            variant="ghost"
            color="neutral"
            icon="i-lucide-pencil"
            :aria-label="tr('编辑用户', 'Edit user')"
            :title="tr('编辑用户', 'Edit user')"
            :disabled="busy"
            @click="edit(account)"
          />
          <UButton
            size="sm"
            variant="ghost"
            color="error"
            icon="i-lucide-trash-2"
            :aria-label="tr('删除用户', 'Delete user')"
            :title="account.id === user?.id ? tr('不能删除当前账号', 'Cannot delete your account') : tr('删除用户', 'Delete user')"
            :disabled="busy || account.imageCount > 0 || account.id === user?.id"
            @click="remove(account)"
          />
        </div>
      </div>
    </div>
    <PaginationBar
      :page="page"
      :total-pages="pages"
      :total="total"
      :page-size="pageSize"
      :unit="tr('位用户', 'users')"
      :loading="loading || busy"
      hide-single-page
      @update:page="movePage"
      @update:page-size="changePageSize"
    />
    <UModal
      v-model:open="open"
      :title="selected ? tr('编辑用户', 'Edit user') : tr('创建用户', 'Create user')"
      :description="tr('设置登录信息、角色及存储权限。', 'Configure sign-in details, role and storage access.')"
      :dismissible="!busy"
      :ui="{ content: 'sm:max-w-xl', footer: 'justify-end' }"
    >
      <template #body>
        <form
          id="account-form"
          class="space-y-5"
          @submit.prevent="save"
        >
          <div class="grid items-start gap-4 sm:grid-cols-2">
            <UFormField
              :label="tr('用户名', 'Username')"
              :help="tr('3–32 位字母、数字或下划线', '3–32 letters, digits or underscores')"
              required
            >
              <UInput
                v-model="draft.username"
                :disabled="!!selected"
                autocomplete="username"
                data-testid="account-username"
                class="w-full"
              />
            </UFormField>
            <UFormField
              :label="tr('角色', 'Role')"
              required
            >
              <USelect
                v-model="draft.role"
                :items="[{ label: tr('普通用户', 'User'), value: 'user' }, { label: tr('管理员', 'Administrator'), value: 'admin' }]"
                :disabled="ownAccount"
                data-testid="account-role"
                class="w-full"
              />
            </UFormField>
          </div>
          <UFormField
            :label="selected ? tr('新密码（留空不修改）', 'New password (optional)') : tr('密码', 'Password')"
            :help="tr('至少 8 字节，最多 256 字节', '8–256 bytes')"
            :required="!selected"
          >
            <UInput
              v-model="draft.password"
              :disabled="ownAccount || busy"
              :type="showPassword ? 'text' : 'password'"
              autocomplete="new-password"
              class="w-full"
            >
              <template #trailing>
                <UButton
                  color="neutral"
                  variant="link"
                  size="xs"
                  :icon="showPassword ? 'i-lucide-eye-off' : 'i-lucide-eye'"
                  :aria-label="showPassword ? tr('隐藏密码', 'Hide password') : tr('显示密码', 'Show password')"
                  @click="showPassword = !showPassword"
                />
              </template>
            </UInput>
          </UFormField>
          <div class="space-y-4 border-t border-default pt-4">
            <h3 class="text-sm font-semibold">
              {{ tr('存储与权限', 'Storage & access') }}
            </h3>
            <div class="grid items-start gap-4 sm:grid-cols-2">
              <UFormField
                :label="tr('存储配额（MiB）', 'Quota (MiB)')"
                :help="tr('0 表示不限', '0 means unlimited')"
              >
                <UInput
                  v-model.number="draft.quota"
                  data-testid="account-quota"
                  type="number"
                  min="0"
                  class="w-full"
                />
              </UFormField>
              <UFormField :label="tr('绑定存储', 'Storage binding')">
                <USelect
                  v-model="draft.backendId"
                  data-testid="account-storage"
                  :items="backends"
                  class="w-full"
                />
              </UFormField>
            </div>
            <div class="flex items-center justify-between gap-4 rounded-lg border border-default px-3 py-3">
              <div>
                <p class="text-sm font-medium">
                  {{ tr('账号状态', 'Account status') }}
                </p>
                <p class="mt-1 text-xs text-muted">
                  {{ draft.disabled ? tr('已禁用，无法登录或使用 API', 'Disabled: sign-in and API access blocked') : tr('正常，允许登录及使用 API', 'Active: sign-in and API access allowed') }}
                </p>
              </div>
              <USwitch
                :model-value="!draft.disabled"
                :disabled="ownAccount || busy"
                :aria-label="tr('启用账号', 'Enable account')"
                @update:model-value="draft.disabled = !$event"
              />
            </div>
          </div>
        </form>
      </template>
      <template #footer>
        <UButton
          color="neutral"
          variant="outline"
          :disabled="busy"
          :label="tr('取消', 'Cancel')"
          @click="open = false"
        />
        <UButton
          type="submit"
          form="account-form"
          :loading="busy"
          :label="selected ? tr('保存修改', 'Save changes') : tr('创建用户', 'Create user')"
        />
      </template>
    </UModal>
    <UModal
      v-model:open="removeOpen"
      :title="tr('删除用户', 'Delete user')"
      :description="tr('确定删除账号 ' + (removeTarget?.username || '') + '？此操作不可撤销。', 'Delete account ' + (removeTarget?.username || '') + '? This cannot be undone.')"
      :dismissible="!busy"
    >
      <template #footer>
        <UButton
          color="neutral"
          variant="outline"
          :disabled="busy"
          :label="tr('取消', 'Cancel')"
          @click="removeOpen = false"
        />
        <UButton
          color="error"
          :loading="busy"
          :label="tr('确认删除', 'Delete')"
          @click="confirmRemove"
        />
      </template>
    </UModal>
  </section>
</template>
