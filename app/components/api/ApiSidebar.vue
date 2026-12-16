<script setup lang="ts">
import type { ApiDocCategory, ApiDocEndpoint } from '~/composables/useApiDocs'

const props = defineProps<{
  endpoints: ApiDocEndpoint[]
  activeId: string
}>()

const emit = defineEmits<{
  select: [id: string]
}>()

const { t } = useI18n()
const search = ref('')
const docsUrl = 'https://muxui.com/posts/pichost-api-backup/#api-reference'

const categories: { key: ApiDocCategory, labelKey: string }[] = [
  { key: 'image', labelKey: 'api.categories.image' },
  { key: 'extension', labelKey: 'api.categories.extension' },
  { key: 'system', labelKey: 'api.categories.system' }
]

const filteredEndpoints = computed(() => {
  const q = search.value.trim().toLowerCase()
  if (!q) return props.endpoints
  return props.endpoints.filter((endpoint) => {
    const title = t(endpoint.titleKey).toLowerCase()
    const path = endpoint.path.toLowerCase()
    return title.includes(q) || path.includes(q) || endpoint.method.toLowerCase().includes(q)
  })
})

function endpointsForCategory(category: ApiDocCategory) {
  return filteredEndpoints.value.filter(endpoint => endpoint.category === category)
}

function onSelect(id: string) {
  emit('select', id)
}

function onSearchKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    search.value = ''
    event.preventDefault()
  }
}
</script>

<template>
  <aside class="flex w-full shrink-0 flex-col border-b border-default bg-default lg:w-56 lg:border-b-0 lg:border-r lg:bg-neutral-50 dark:lg:bg-neutral-900/30 xl:w-60">
    <div class="border-b border-default p-3 sm:p-4">
      <UInput
        id="api-endpoint-search"
        v-model="search"
        class="w-full"
        :placeholder="t('api.searchPlaceholder')"
        icon="i-lucide-search"
        size="sm"
        @keydown="onSearchKeydown"
      />
    </div>

    <nav class="flex-1 overflow-y-auto p-2 sm:p-3">
      <div
        v-for="category in categories"
        :key="category.key"
        class="mb-4"
      >
        <p
          v-if="endpointsForCategory(category.key).length"
          class="mb-1.5 px-2 text-xs font-medium text-muted"
        >
          {{ t(category.labelKey) }}
        </p>
        <ul class="space-y-0.5">
          <li
            v-for="endpoint in endpointsForCategory(category.key)"
            :key="endpoint.id"
          >
            <button
              type="button"
              class="flex w-full cursor-pointer items-start gap-2 rounded-lg px-2 py-2.5 text-left text-sm font-medium leading-snug transition-colors focus-visible:outline-2 focus-visible:outline-primary"
              :class="activeId === endpoint.id
                ? 'bg-primary/10 text-primary'
                : 'text-muted hover:bg-muted/40 hover:text-highlighted'"
              :aria-current="activeId === endpoint.id ? 'page' : undefined"
              @click="onSelect(endpoint.id)"
            >
              <span class="flex w-12 shrink-0 justify-center pt-0.5"><ApiMethodBadge :method="endpoint.method" /></span>
              <span class="min-w-0 flex-1 break-keep [overflow-wrap:anywhere]">{{ t(endpoint.titleKey) }}</span>
            </button>
          </li>
        </ul>
      </div>
    </nav>

    <div class="hidden border-t border-default p-3 sm:p-4 lg:block">
      <div class="rounded-xl border border-primary/15 bg-primary/5 p-3">
        <div class="flex items-start gap-2.5">
          <UIcon
            name="i-lucide-book-open"
            class="mt-0.5 size-4 shrink-0 text-primary"
          />
          <div class="min-w-0 space-y-2">
            <p class="text-xs font-medium text-highlighted">
              {{ t('api.helpTitle') }}
            </p>
            <p class="text-xs leading-relaxed text-muted">
              {{ t('api.helpSubtitle') }}
            </p>
            <UButton
              :label="t('api.viewDocs')"
              icon="i-lucide-external-link"
              size="xs"
              variant="outline"
              color="neutral"
              :to="docsUrl"
              target="_blank"
              rel="noopener noreferrer"
            />
          </div>
        </div>
      </div>
    </div>
  </aside>
</template>
