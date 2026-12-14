<script setup lang="ts">
import type { CdnRoute } from '~/types/cdn'

interface PurgeConfig {
  provider: string
  zoneId: string
  accessId: string
  secret: string
  endpoint: string
}
interface PurgeStatus {
  routes: CdnRoute[]
  configs: Record<string, PurgeConfig>
  pending: number
  failed: number
}
const { locale } = useI18n()
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const toast = useToast()
const data = ref<PurgeStatus | null>(null)
const origin = ref('')
const busy = ref(false)
const draft = ref<PurgeConfig>({ provider: 'none', zoneId: '', accessId: '', secret: '', endpoint: '' })
const providers = computed(() => [
  { label: tr('关闭', 'Disabled'), value: 'none' },
  { label: 'Cloudflare', value: 'cloudflare' },
  { label: 'EdgeOne', value: 'edgeone' },
  { label: 'Tencent Cloud CDN', value: 'tencent-cdn' },
  { label: 'Webhook', value: 'webhook' }
])
const routeItems = computed(() => (data.value?.routes ?? []).map(route => ({ label: route.name, value: route.origin })))
async function load() {
  try {
    data.value = await $fetch<PurgeStatus>('/api/admin/cdn-purge')
    if (!routeItems.value.some(route => route.value === origin.value)) origin.value = routeItems.value[0]?.value ?? ''
    resetDraft()
  } catch {
    toast.add({ title: tr('读取失败', 'Load failed'), color: 'error' })
  }
}
function resetDraft() {
  draft.value = { provider: 'none', zoneId: '', accessId: '', secret: '', endpoint: '', ...data.value?.configs[origin.value] }
}
watch(origin, resetDraft)
onMounted(load)
async function save() {
  busy.value = true
  try {
    data.value = await $fetch<PurgeStatus>('/api/admin/cdn-purge', { method: 'PATCH', body: { origin: origin.value, ...draft.value } })
    draft.value.secret = ''
    toast.add({ title: tr('缓存刷新设置已保存', 'Purge settings saved'), color: 'success' })
  } catch {
    toast.add({ title: tr('保存失败，请检查配置', 'Save failed; check configuration'), color: 'error' })
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="space-y-3 rounded-lg border border-default p-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 class="text-sm font-semibold">
        {{ tr('自动缓存刷新', 'Automatic cache purge') }}
      </h3>
      <UButton
        size="sm"
        variant="ghost"
        icon="i-lucide-refresh-cw"
        :label="tr('刷新状态', 'Refresh status')"
        @click="load"
      />
    </div>
    <p class="text-xs text-muted">
      {{ tr('先保存线路，再刷新此处。原生支持 Cloudflare、EdgeOne、腾讯云 CDN；其他平台可接入自建 HTTPS Webhook。', 'Save routes first, then refresh here. Native purge: Cloudflare, EdgeOne and Tencent CDN. Other providers can use an HTTPS webhook.') }}
    </p>
    <div
      v-if="routeItems.length"
      class="space-y-3"
    >
      <UFormField :label="tr('目标线路', 'Route')">
        <USelect
          v-model="origin"
          :items="routeItems"
          size="sm"
          class="w-full"
        />
      </UFormField>
      <UFormField :label="tr('缓存刷新方式', 'Purge adapter')">
        <USelect
          v-model="draft.provider"
          :items="providers"
          size="sm"
          class="w-full"
        />
      </UFormField>
      <div
        v-if="draft.provider !== 'none'"
        class="grid gap-3 sm:grid-cols-2"
      >
        <UFormField
          v-if="draft.provider === 'cloudflare' || draft.provider === 'edgeone'"
          label="Zone ID"
        >
          <UInput
            v-model="draft.zoneId"
            size="sm"
            class="w-full"
          />
        </UFormField>
        <UFormField
          v-if="draft.provider === 'edgeone' || draft.provider === 'tencent-cdn'"
          label="SecretId"
        >
          <UInput
            v-model="draft.accessId"
            size="sm"
            class="w-full"
          />
        </UFormField>
        <UFormField
          v-if="draft.provider === 'webhook'"
          label="HTTPS Webhook"
        >
          <UInput
            v-model="draft.endpoint"
            size="sm"
            class="w-full"
          />
        </UFormField>
        <UFormField :label="tr('API 密钥 / Token', 'API secret / token')">
          <UInput
            v-model="draft.secret"
            type="password"
            autocomplete="new-password"
            :placeholder="tr('留空保留已有密钥', 'Leave empty to keep saved secret')"
            size="sm"
            class="w-full"
          />
        </UFormField>
      </div>
      <UButton
        size="sm"
        :loading="busy"
        :label="tr('保存刷新配置', 'Save purge settings')"
        @click="save"
      />
    </div>
    <p
      v-if="data"
      class="text-xs text-muted"
    >
      {{ tr('待提交刷新', 'Pending purge') }}: {{ data.pending }} · {{ tr('重试中', 'Retrying') }}: {{ data.failed }}
    </p>
  </div>
</template>
