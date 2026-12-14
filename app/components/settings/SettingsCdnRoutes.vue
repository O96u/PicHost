<script setup lang="ts">
import type { CdnRoute } from '~/types/cdn'

const routes = defineModel<CdnRoute[]>({ required: true })
defineProps<{ separation: boolean }>()
const { locale } = useI18n()
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const presets = computed(() => [
  'Cloudflare · ' + tr('海外', 'Global'),
  'Cloudflare · CN ' + tr('优选', 'Optimized'),
  'EdgeOne · ' + tr('海外', 'Global'),
  'EdgeOne · ' + tr('大陆', 'China mainland'),
  'ESA · ' + tr('大陆', 'China mainland'),
  'ESA · ' + tr('海外', 'Global'),
  tr('失控的防御系统 · 海外', 'SCDN · Global'),
  tr('失控的防御系统 · Anycast', 'SCDN · Anycast'),
  '腾讯云 CDN', '阿里云 CDN', '华为云 CDN', '火山引擎 CDN', '七牛云 CDN', '又拍云 CDN', '百度智能云 CDN', '网宿科技 CDN', 'AWS CloudFront', 'Bunny CDN', 'Fastly'
].map(name => ({ label: name, value: name })).concat([{ label: tr('自定义线路', 'Custom route'), value: 'custom' }]))
const preset = ref('custom')
const checking = ref('')
const checks = ref<Record<string, string>>({})
async function check(origin: string) {
  if (checking.value) return
  checking.value = origin
  try {
    const data = await $fetch<{ ok: boolean, latencyMs?: number, message?: string }>('/api/admin/cdn-check', { method: 'POST', body: { origin } })
    checks.value[origin] = data.ok ? tr('回源正常', 'Origin reachable') + ' · ' + data.latencyMs + ' ms' : data.message ?? tr('连接失败', 'Connection failed')
  } catch {
    checks.value[origin] = tr('请先保存线路，检查域名及 HTTPS', 'Save the route first; check domain and HTTPS')
  } finally {
    checking.value = ''
  }
}
function add() {
  if (routes.value.length >= 24) return
  routes.value = [...routes.value, { name: preset.value === 'custom' ? '' : preset.value, origin: '', enabled: true }]
}
function change(index: number, patch: Partial<CdnRoute>) {
  routes.value = routes.value.map((route, i) => i === index ? { ...route, ...patch } : route)
}
function remove(index: number) {
  routes.value = routes.value.filter((_, i) => i !== index)
}
</script>

<template>
  <SettingsSection :title="tr('CDN 线路管理', 'CDN delivery routes')">
    <div class="space-y-4">
      <p class="text-xs leading-relaxed text-muted">
        {{ tr('默认线路沿用图片域名。请先在 CDN 服务商配置 HTTPS 域名和回源，保留访问 Host 或可信反代 Host。预设不提供免费账户或自动配置。', 'Configure HTTPS and origin routing at your CDN first. Presets do not provision CDN accounts.') }}
      </p>
      <p
        v-if="!separation"
        class="rounded-lg bg-muted p-3 text-xs text-muted"
      >
        {{ tr('请先启用双域名分离，避免 CDN 域名暴露管理后台。', 'Enable domain separation first to protect the admin UI.') }}
      </p>
      <div
        v-for="(route, index) in routes"
        :key="index"
        class="space-y-3 rounded-lg border border-default p-3"
      >
        <div class="grid gap-3 sm:grid-cols-2">
          <UFormField :label="tr('线路名称', 'Route name')">
            <UInput
              :model-value="route.name"
              size="sm"
              maxlength="64"
              class="w-full"
              @update:model-value="change(index, { name: String($event) })"
            />
          </UFormField>
          <UFormField :label="tr('HTTPS 访问域名', 'HTTPS origin')">
            <UInput
              :model-value="route.origin"
              placeholder="https://cdn.example.com"
              size="sm"
              class="w-full font-mono"
              @update:model-value="change(index, { origin: String($event) })"
            />
          </UFormField>
        </div>
        <div class="flex items-center justify-between gap-3">
          <USwitch
            :model-value="route.enabled"
            :label="tr('启用线路', 'Enable route')"
            @update:model-value="change(index, { enabled: $event })"
          />
          <UButton
            size="sm"
            variant="outline"
            icon="i-lucide-activity"
            :label="tr('检测连接', 'Test connection')"
            :loading="checking === route.origin"
            :disabled="!route.enabled || !route.origin || !!checking"
            @click="check(route.origin)"
          />
          <UButton
            size="sm"
            color="error"
            variant="ghost"
            icon="i-lucide-trash-2"
            :label="tr('移除', 'Remove')"
            @click="remove(index)"
          />
        </div>
        <p
          v-if="checks[route.origin]"
          class="break-all text-xs text-muted"
        >
          {{ checks[route.origin] }}
        </p>
      </div>
      <div class="flex flex-col gap-2 sm:flex-row">
        <USelect
          v-model="preset"
          :items="presets"
          size="sm"
          class="min-w-0 flex-1"
          :aria-label="tr('CDN 服务商预设', 'CDN provider preset')"
        />
        <UButton
          size="sm"
          icon="i-lucide-plus"
          :label="tr('添加线路', 'Add route')"
          :disabled="!separation || routes.length >= 24"
          @click="add"
        />
      </div>
      <SettingsCdnPurge />
      <p class="text-xs text-muted">
        {{ tr('请遵守源站 Cache-Control，不要强制缓存受保护图片。国内节点通常需要备案。', 'Respect origin Cache-Control. Mainland China generally requires ICP filing.') }}
      </p>
    </div>
  </SettingsSection>
</template>
