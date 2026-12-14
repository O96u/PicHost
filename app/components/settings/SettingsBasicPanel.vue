<script setup lang="ts">
interface BasicSettings {
  siteName: string
  siteDescription: string
  siteLogo: string
  siteFavicon: string
  defaultLocale: string
  defaultTheme: string
  siteTimeZone: string
  allowRegistration: boolean
}

const { t, locale } = useI18n()
const { handleAuthError } = useAuth()
const { refreshBranding } = useSiteBranding()
const toast = useToast()
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const saved = ref<BasicSettings | null>(null)
const draft = ref<BasicSettings | null>(null)
const loading = ref(false)
const saving = ref(false)
const assetBusy = ref(false)
const faviconBusy = ref(false)
const busy = computed(() => saving.value || assetBusy.value || faviconBusy.value)
const fields = ['siteName', 'siteDescription', 'siteLogo', 'siteFavicon', 'defaultLocale', 'defaultTheme', 'siteTimeZone', 'allowRegistration'] as const
const changes = computed(() => {
  const next = draft.value
  const previous = saved.value
  if (!next || !previous) return {}
  return Object.fromEntries(fields.filter(key => next[key] !== previous[key]).map(key => [key, next[key]]))
})
const dirty = computed(() => Object.keys(changes.value).length > 0)
const valid = computed(() => !!draft.value?.siteName.trim() && Array.from(draft.value.siteName.trim()).length <= 120 && Array.from(draft.value.siteDescription).length <= 300 && !!draft.value.siteTimeZone.trim())
const languageOptions = computed(() => [
  { label: tr('跟随浏览器', 'Follow browser'), value: 'browser' },
  { label: '简体中文', value: 'zh-CN' },
  { label: 'English', value: 'en' }
])
const themeOptions = computed(() => [
  { label: t('theme.system'), value: 'system' },
  { label: t('theme.light'), value: 'light' },
  { label: t('theme.dark'), value: 'dark' }
])
const timeZones = computed(() => {
  const zones = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : ['Asia/Shanghai', 'Asia/Hong_Kong', 'Asia/Tokyo', 'America/Los_Angeles', 'America/New_York', 'Europe/London']
  return [...new Set(['UTC', 'Asia/Shanghai', ...(draft.value?.siteTimeZone ? [draft.value.siteTimeZone] : []), ...zones])]
})

function apply(data: BasicSettings) {
  const next = Object.fromEntries(fields.map(key => [key, data[key]])) as unknown as BasicSettings
  saved.value = next
  draft.value = { ...next }
}

async function load() {
  loading.value = true
  try {
    apply(await $fetch<BasicSettings>('/api/settings'))
  } catch (error) {
    handleAuthError(error)
    toast.add({ title: t('settings.loadFailed'), color: 'error' })
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!dirty.value || busy.value || !valid.value) return
  saving.value = true
  try {
    apply(await $fetch<BasicSettings>('/api/settings', { method: 'PATCH', body: changes.value }))
    toast.add({ title: t('settings.saved'), color: 'success' })
    try {
      await refreshBranding()
    } catch {
      toast.add({ title: tr('设置已保存，请刷新页面以应用站点外观。', 'Settings saved. Reload to apply branding.'), color: 'warning' })
    }
  } catch (error) {
    handleAuthError(error)
    toast.add({ title: t('settings.saveFailed'), color: 'error' })
  } finally {
    saving.value = false
  }
}

function discard() {
  if (saved.value && !busy.value) draft.value = { ...saved.value }
}

onMounted(load)
</script>

<template>
  <SettingsPanel v-if="draft">
    <SettingsSection
      :title="tr('站点信息', 'Site identity')"
      :hint="tr('设置网站标题、说明以及对访客展示的品牌标识。', 'Configure the site title, description and public branding.')"
    >
      <div class="space-y-4 py-4">
        <UFormField
          :label="tr('站点名称', 'Site name')"
          required
        >
          <UInput
            v-model="draft.siteName"
            :maxlength="120"
            :disabled="saving"
            class="w-full"
            data-testid="site-name"
          />
        </UFormField>
        <UFormField
          :label="tr('站点描述', 'Site description')"
          :help="tr('留空时使用产品默认描述。', 'Leave empty to use the product description.')"
        >
          <UInput
            v-model="draft.siteDescription"
            :maxlength="300"
            :disabled="saving"
            class="w-full"
            data-testid="site-description"
          />
        </UFormField>
        <div class="grid min-w-0 gap-3 sm:grid-cols-2">
          <SettingsBrandAsset
            v-model="draft.siteLogo"
            v-model:busy="assetBusy"
            :label="tr('站点 Logo', 'Site logo')"
            :size="256"
            :disabled="saving"
            kind="logo"
          />
          <SettingsBrandAsset
            v-model="draft.siteFavicon"
            v-model:busy="faviconBusy"
            :label="tr('浏览器图标', 'Favicon')"
            :size="64"
            :disabled="saving"
            kind="favicon"
          />
        </div>
      </div>
    </SettingsSection>

    <SettingsSection
      :title="tr('默认设置', 'Site defaults')"
      :hint="tr('语言与主题为站点默认值，用户可以自行切换。', 'Language and theme are site defaults; users may choose their own.')"
    >
      <div class="divide-y divide-default">
        <div class="flex flex-col gap-2 py-4 sm:flex-row sm:items-center sm:justify-between">
          <span class="text-sm font-medium">{{ tr('默认语言', 'Default language') }}</span>
          <USelect
            v-model="draft.defaultLocale"
            :items="languageOptions"
            :disabled="saving"
            :aria-label="tr('默认语言', 'Default language')"
            class="w-full sm:w-48"
          />
        </div>
        <div class="flex flex-col gap-2 py-4 sm:flex-row sm:items-center sm:justify-between">
          <span class="text-sm font-medium">{{ tr('默认主题', 'Default theme') }}</span>
          <USelect
            v-model="draft.defaultTheme"
            :items="themeOptions"
            :disabled="saving"
            :aria-label="tr('默认主题', 'Default theme')"
            class="w-full sm:w-48"
          />
        </div>
        <div class="flex flex-col gap-2 py-4 sm:flex-row sm:items-center sm:justify-between">
          <div class="min-w-0">
            <p class="text-sm font-medium">
              {{ tr('站点时区', 'Site time zone') }}
            </p>
            <p class="mt-1 text-xs text-muted">
              {{ tr('用于日志日期和上传统计；不改变存储路径或保留时长。', 'Used for log dates and upload statistics; does not alter paths or retention durations.') }}
            </p>
          </div>
          <USelectMenu
            v-model="draft.siteTimeZone"
            :items="timeZones"
            :disabled="saving"
            :aria-label="tr('站点时区', 'Site time zone')"
            class="w-full min-w-0 sm:w-56 sm:shrink-0"
          />
        </div>
        <SettingsToggleRow
          v-model="draft.allowRegistration"
          :title="t('settings.allowRegistration')"
          :hint="t('settings.allowRegistrationHint')"
          :disabled="saving"
        />
      </div>
    </SettingsSection>

    <div class="flex flex-wrap items-center justify-end gap-2">
      <span
        v-if="dirty"
        class="mr-auto text-xs text-muted"
      >{{ t('settings.unsavedChanges') }}</span>
      <UButton
        color="neutral"
        variant="outline"
        :disabled="!dirty || busy"
        :label="tr('撤销修改', 'Discard changes')"
        @click="discard"
      />
      <UButton
        icon="i-lucide-save"
        :disabled="!dirty || !valid || busy"
        :loading="saving"
        :label="t('settings.saveSettings')"
        data-testid="basic-save"
        @click="save"
      />
    </div>
  </SettingsPanel>
  <div
    v-else
    class="flex flex-col items-center gap-3 py-12 text-sm text-muted"
  >
    <UIcon
      v-if="loading"
      name="i-lucide-loader-circle"
      class="size-6 animate-spin"
    />
    <UButton
      v-else
      color="neutral"
      variant="outline"
      :label="tr('重新加载', 'Reload')"
      @click="load"
    />
  </div>
</template>
