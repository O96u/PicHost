<script setup lang="ts">
import { copyText } from '~/utils/copyText'

interface Rule {
  id: number
  name: string
  path: string
  enabled: boolean
  allImages: boolean
  userId: number
  tagMode: 'or' | 'and'
  invalid: boolean
  allowTagIds: number[]
  denyTagIds: number[]
}
interface RandomState {
  enabled: boolean
  items: Rule[]
  tags: { id: number, name: string, username: string }[]
  users: { id: number, username: string }[]
  imageBaseUrl: string
}

const { t } = useI18n()
const toast = useToast()
const { handleAuthError } = useAuth()
const endpoint = '/api/admin/random-routes'
const state = ref<RandomState | null>(null)
const busy = ref(false)
const draft = ref<Rule | null>(null)
const removeRule = ref<Rule | null>(null)
const loading = ref(true)
const failed = ref(false)
const userOptions = computed(() => [{ label: t('random.allUsers'), value: 0 }, ...(state.value?.users ?? []).map(user => ({ label: user.username, value: user.id }))])
const tagOptions = computed(() => (state.value?.tags ?? []).map(tag => ({ label: `${tag.name} · ${tag.username}`, value: tag.id })))
const allowOptions = computed(() => tagOptions.value.filter(tag => !draft.value?.denyTagIds.includes(tag.value)))
const denyOptions = computed(() => tagOptions.value.filter(tag => !draft.value?.allowTagIds.includes(tag.value)))
const canSave = computed(() => !!draft.value && !!draft.value.name.trim() && /^[a-z0-9][a-z0-9_-]{0,63}$/.test(draft.value.path) && (draft.value.allImages || draft.value.allowTagIds.length > 0 || !draft.value.enabled))

function report(error: unknown) {
  handleAuthError(error)
  toast.add({ title: t('random.failed'), color: 'error' })
}

async function load() {
  loading.value = true
  failed.value = false
  try {
    state.value = await $fetch<RandomState>(endpoint, { credentials: 'include' })
  } catch (error) {
    failed.value = true
    report(error)
  } finally {
    loading.value = false
  }
}
onMounted(load)

function edit(rule?: Rule) {
  draft.value = rule
    ? { ...rule, allowTagIds: [...rule.allowTagIds], denyTagIds: [...rule.denyTagIds] }
    : {
        id: 0, name: '', path: '', enabled: true, allImages: false, userId: 0, tagMode: 'or', invalid: false, allowTagIds: [], denyTagIds: []
      }
}
function names(ids: number[]) {
  return tagOptions.value.filter(tag => ids.includes(tag.value)).map(tag => tag.label).join(', ') || '—'
}
function link(rule: Rule) {
  return (state.value?.imageBaseUrl ?? '').replace(/\/$/, '') + '/' + rule.path
}
async function copy(rule: Rule) {
  try {
    await copyText(link(rule))
    toast.add({ title: t('random.copied'), color: 'success' })
  } catch (error) {
    report(error)
  }
}
async function mutate(path: string, method: 'POST' | 'PATCH' | 'DELETE', body?: object) {
  busy.value = true
  try {
    await $fetch(path, { method, credentials: 'include', body })
    await load()
    return true
  } catch (error) {
    report(error)
    return false
  } finally {
    busy.value = false
  }
}
async function save() {
  if (!draft.value || !canSave.value || busy.value) return
  const rule = { ...draft.value, allowTagIds: draft.value.allImages ? [] : draft.value.allowTagIds }
  if (await mutate(rule.id ? `${endpoint}/${rule.id}` : endpoint, rule.id ? 'PATCH' : 'POST', rule)) draft.value = null
}
async function toggleRule(rule: Rule, enabled: boolean) {
  if (!rule.invalid && !busy.value) await mutate(`${endpoint}/${rule.id}`, 'PATCH', { ...rule, enabled })
}
async function confirmDelete() {
  if (removeRule.value && await mutate(`${endpoint}/${removeRule.value.id}`, 'DELETE')) removeRule.value = null
}
</script>

<template>
  <SettingsPanel>
    <div
      v-if="loading && !state"
      class="py-12 text-center text-muted"
    >
      <UIcon
        name="i-lucide-loader-circle"
        class="size-6 animate-spin"
      />
    </div>
    <UButton
      v-else-if="failed && !state"
      :label="t('random.retry')"
      @click="load"
    />
    <template v-if="state">
      <SettingsSection :title="t('random.service')">
        <SettingsToggleRow
          :model-value="state.enabled"
          :title="t('random.enable')"
          :hint="t('random.serviceHint')"
          :disabled="busy"
          @update:model-value="mutate(endpoint, 'PATCH', { enabled: $event })"
        />
      </SettingsSection>
      <SettingsSection :title="t('random.rules')">
        <div class="flex justify-end py-3">
          <UButton
            icon="i-lucide-plus"
            :label="t('random.add')"
            :disabled="busy"
            @click="edit()"
          />
        </div>
        <p
          v-if="!state.items.length"
          class="py-8 text-center text-sm text-muted"
        >
          {{ t('random.empty') }}
        </p>
        <div
          v-for="rule in state.items"
          :key="rule.id"
          class="mb-3 space-y-3 rounded-xl border border-default p-4"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex min-w-0 flex-wrap items-center gap-2">
              <span class="font-medium break-all">{{ rule.name }}</span>
              <UBadge
                v-if="rule.invalid"
                color="warning"
                variant="subtle"
              >
                {{ t('random.invalid') }}
              </UBadge>
              <UBadge
                v-else
                :color="state.enabled && rule.enabled ? 'success' : 'neutral'"
                variant="subtle"
              >
                {{ state.enabled && rule.enabled ? t('random.active') : t('random.inactive') }}
              </UBadge>
            </div>
            <USwitch
              :model-value="rule.enabled"
              :disabled="busy || rule.invalid"
              :aria-label="rule.name"
              @update:model-value="toggleRule(rule, $event)"
            />
          </div>
          <div class="flex items-center gap-2 rounded-lg bg-muted/40 p-2">
            <span class="min-w-0 flex-1 break-all font-mono text-xs">{{ link(rule) }}</span>
            <UButton
              icon="i-lucide-copy"
              color="neutral"
              variant="ghost"
              size="sm"
              :aria-label="t('random.copy')"
              @click="copy(rule)"
            />
          </div>
          <p class="text-xs text-muted">
            {{ t('random.allow') }}: {{ rule.allImages ? t('random.allImages') : names(rule.allowTagIds) }}
          </p>
          <p class="text-xs text-muted">
            {{ t('random.deny') }}: {{ names(rule.denyTagIds) }}
          </p>
          <div class="flex justify-end gap-2">
            <UButton
              color="neutral"
              variant="outline"
              size="sm"
              :label="t('random.edit')"
              :disabled="busy"
              @click="edit(rule)"
            />
            <UButton
              color="error"
              variant="ghost"
              size="sm"
              :label="t('random.delete')"
              :disabled="busy"
              @click="removeRule = rule"
            />
          </div>
        </div>
      </SettingsSection>
      <UModal
        :open="!!draft"
        :title="draft?.id ? t('random.edit') : t('random.add')"
        @update:open="value => { if (!value && !busy) draft = null }"
      >
        <template #body>
          <div
            v-if="draft"
            class="space-y-4"
          >
            <UAlert
              v-if="draft.invalid"
              color="warning"
              variant="soft"
              :description="t('random.invalidHint')"
            />
            <UFormField :label="t('random.name')">
              <UInput
                v-model="draft.name"
                maxlength="80"
                class="w-full"
              />
            </UFormField>
            <UFormField
              :label="t('random.path')"
              :hint="t('random.pathHint')"
            >
              <UInput
                v-model="draft.path"
                placeholder="cover"
                maxlength="64"
                class="w-full"
              />
            </UFormField>
            <UFormField :label="t('random.scope')">
              <USelect
                v-model="draft.userId"
                :items="userOptions"
                class="w-full"
              />
            </UFormField>
            <SettingsToggleRow
              :model-value="draft.allImages"
              :title="t('random.allImages')"
              :hint="t('random.allHint')"
              @update:model-value="value => { if (draft) { draft.allImages = value; if (value) draft.allowTagIds = [] } }"
            />
            <UFormField
              v-if="!draft.allImages"
              :label="t('random.allow')"
            >
              <USelectMenu
                v-model="draft.allowTagIds"
                :items="allowOptions"
                value-key="value"
                multiple
                class="w-full"
              />
            </UFormField>
            <UFormField
              v-if="!draft.allImages"
              :label="t('random.match')"
            >
              <USelect
                v-model="draft.tagMode"
                :items="[{ label: t('random.any'), value: 'or' }, { label: t('random.every'), value: 'and' }]"
                class="w-full"
              />
            </UFormField>
            <UFormField
              :label="t('random.deny')"
              :hint="t('random.denyHint')"
            >
              <USelectMenu
                v-model="draft.denyTagIds"
                :items="denyOptions"
                value-key="value"
                multiple
                class="w-full"
              />
            </UFormField>
            <SettingsToggleRow
              v-model="draft.enabled"
              :title="t('random.active')"
            />
          </div>
        </template>
        <template #footer>
          <div class="flex w-full justify-end gap-2">
            <UButton
              color="neutral"
              variant="outline"
              :label="t('random.cancel')"
              :disabled="busy"
              @click="draft = null"
            />
            <UButton
              :label="t('random.save')"
              :loading="busy"
              :disabled="!canSave"
              @click="save"
            />
          </div>
        </template>
      </UModal>
      <UModal
        :open="!!removeRule"
        :title="t('random.delete')"
        @update:open="value => { if (!value && !busy) removeRule = null }"
      >
        <template #body>
          {{ t('random.deleteHint', { name: removeRule?.name }) }}
        </template>
        <template #footer>
          <UButton
            color="neutral"
            variant="outline"
            :label="t('random.cancel')"
            :disabled="busy"
            @click="removeRule = null"
          />
          <UButton
            color="error"
            :label="t('random.delete')"
            :loading="busy"
            @click="confirmDelete"
          />
        </template>
      </UModal>
    </template>
  </SettingsPanel>
</template>
