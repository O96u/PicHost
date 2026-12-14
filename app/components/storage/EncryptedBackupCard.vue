<script setup lang="ts">
const props = defineProps<{
  packages: { label: string, value: string }[]
  disabled: boolean
  operation: 'export' | 'verify' | 'copy' | 'audit' | 'database' | null
}>()

const password = defineModel<string>('password', { required: true })
const archiveName = defineModel<string>('archiveName', { required: true })
const emit = defineEmits<{ export: [], verify: [] }>()
const { locale } = useI18n()
const tr = (zh: string, en: string) => locale.value === 'zh-CN' ? zh : en
const showPassword = ref(false)
const passwordBytes = computed(() => new TextEncoder().encode(password.value).length)
const validPassword = computed(() => passwordBytes.value >= 12 && passwordBytes.value <= 256)
const validArchive = computed(() => props.packages.some(item => item.value === archiveName.value))

watch(password, (value) => {
  if (!value) showPassword.value = false
})
</script>

<template>
  <article
    class="flex h-full min-w-0 flex-col rounded-xl border border-default bg-elevated p-4 sm:p-5"
    data-testid="encrypted-backup-card"
  >
    <header class="flex items-start gap-3">
      <div class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
        <UIcon
          name="i-lucide-shield-check"
          class="size-5"
        />
      </div>
      <div class="min-w-0">
        <h3 class="text-base font-semibold">
          {{ tr('加密整站备份', 'Encrypted site backup') }}
        </h3>
        <p class="mt-0.5 text-sm text-muted">
          {{ tr('包含账号、配置、密钥及回收站。', 'Includes accounts, settings, keys and trash.') }}
        </p>
      </div>
    </header>

    <div class="mt-4 min-w-0 space-y-4">
      <UFormField
        :label="tr('备份密码', 'Backup password')"
        :help="tr('创建和验证共用此密码，12–256 字节。密码不会保存。', 'Shared for creation and verification, 12–256 bytes. The password is not stored.')"
        :error="passwordBytes > 256 ? tr('密码不能超过 256 字节', 'Password exceeds 256 bytes') : undefined"
      >
        <UInput
          v-model="password"
          :type="showPassword ? 'text' : 'password'"
          autocomplete="new-password"
          :placeholder="tr('输入备份密码', 'Enter backup password')"
          :disabled="disabled"
          class="w-full"
          size="md"
          data-testid="encrypted-backup-password"
        >
          <template #trailing>
            <UButton
              type="button"
              color="neutral"
              variant="link"
              size="sm"
              :icon="showPassword ? 'i-lucide-eye-off' : 'i-lucide-eye'"
              :aria-label="showPassword ? tr('隐藏密码', 'Hide password') : tr('显示密码', 'Show password')"
              :disabled="disabled"
              @click="showPassword = !showPassword"
            />
          </template>
        </UInput>
      </UFormField>
      <UButton
        type="button"
        icon="i-lucide-lock"
        size="sm"
        class="w-full justify-center sm:w-auto"
        :loading="operation === 'export'"
        :disabled="disabled || !validPassword"
        :label="tr('创建加密备份', 'Create encrypted backup')"
        data-testid="encrypted-backup-create"
        @click="emit('export')"
      />

      <div class="min-w-0 space-y-3 border-t border-default pt-4">
        <UFormField
          :label="tr('已有加密备份', 'Existing encrypted backup')"
          :help="!packages.length ? tr('暂无加密备份，请先创建。', 'No encrypted backups yet. Create one first.') : undefined"
        >
          <USelect
            v-model="archiveName"
            :items="packages"
            :disabled="disabled || !packages.length"
            :placeholder="tr('选择加密备份', 'Select encrypted backup')"
            :ui="{ value: 'truncate', itemLabel: 'break-all whitespace-normal', content: 'max-w-[calc(100vw-2rem)]' }"
            class="w-full min-w-0"
            :title="archiveName || undefined"
            size="md"
            data-testid="encrypted-backup-select"
          />
        </UFormField>
        <UButton
          type="button"
          icon="i-lucide-shield-check"
          color="neutral"
          variant="outline"
          size="sm"
          class="w-full justify-center sm:w-auto"
          :loading="operation === 'verify'"
          :disabled="disabled || !validArchive || !validPassword"
          :label="tr('验证备份', 'Verify backup')"
          data-testid="encrypted-backup-verify"
          @click="emit('verify')"
        />
      </div>
    </div>

    <p class="mt-auto pt-4 text-xs leading-relaxed text-muted">
      <UIcon
        name="i-lucide-info"
        class="mr-1 size-4 align-text-bottom"
      />
      {{ tr('恢复须停止服务，并用离线 restore-site 命令恢复到不存在的新目录。', 'Stop the service and use the offline restore-site command to restore into a nonexistent directory.') }}
    </p>
  </article>
</template>
