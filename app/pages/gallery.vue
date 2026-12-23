<script setup lang="ts">
import type { ImageItem, ImageListResponse } from '~/types/image'
import { copyText } from '~/utils/copyText'

interface StatsResponse {
  trashSupported?: boolean
  trashEnabled?: boolean
  trashRetentionDays?: number
  uploadToday: number
  uploadYesterday: number
  uploadMonth: number
  uploadLastMonth: number
  deleteToday: number
  deleteMonth: number
  uploadTotal: number
  deleteTotal: number
  uploadBytesTotal: number
  storedCount: number
  userCount?: number
  bySource: {
    web: number
    api: number
  }
  storageUsage: {
    usedBytes: number
    totalBytes: number | null
    percent: number | null
  }
}

const {
  items,
  page: galleryPage,
  pageSize: galleryPageSize,
  totalPages: galleryTotalPages,
  total: galleryTotal,
  loading: galleryLoading,
  searchQuery,
  activeSearch,
  fetchList,
  fetchSearch,
  fetchTotal,
  submitSearch,
  goToPage,
  setPageSize,
  removeItems,
  activeStorageBackend,
  setActiveStorageBackend,
  storageBackendOptions,
  activeUploadSource,
  setActiveUploadSource,
  resetFilters,
  loadStorageBackendOptions,
  activeTagIds,
  activeTagMode,
  activeUntaggedOnly,
  setActiveTagFilter,
  toggleTagFilter,
  listQueryParams
} = useImageList()

const { loadCdnRoutes, selectedCdn } = useCdnRoutes()
const imageOrigin = ref('')
const { items: tagItems, fetchTags, batchUpdateTags } = useTags()

const { isChecking, isAuthenticated, checkSession, handleAuthError, fetchStatus, getFetchErrorMessage } = useAuth()
const toast = useToast()
const { t, locale } = useI18n()

const stats = ref<StatsResponse | null>(null)
const statsLoading = ref(false)
const pageRefreshing = computed(() => statsLoading.value || galleryLoading.value)

const selectedKeys = ref<Set<string>>(new Set())
const deletingKeys = ref<Set<string>>(new Set())
const deleteModalOpen = ref(false)
const deleteTargetKeys = ref<string[]>([])
const batchDeleting = ref(false)
const showScrollTop = ref(false)
const previewOpen = ref(false)
const previewImage = ref<ImageItem | null>(null)
const viewMode = ref<'grid' | 'list'>('grid')
const batchTagOpen = ref(false)
const trashOpen = ref(false)
const trashLoading = ref(false)
const trashLoadFailed = ref(false)
const trashItems = ref<ImageItem[]>([])
const trashDetail = ref<ImageItem | null>(null)
const trashDetailOpen = ref(false)
function trashPreviewUrl(item: ImageItem, thumb = false) {
  return `/api/images/trash/preview?key=${encodeURIComponent(item.key)}${thumb ? '&size=thumb' : ''}`
}
function showTrashDetail(item: ImageItem) {
  trashDetail.value = item
  trashDetailOpen.value = true
}
function remainingTrashDays(item: ImageItem) {
  return Math.max(0, Math.ceil((Date.parse(item.purgeAt || '') - Date.now()) / 86400000))
}
watch(trashOpen, (open) => {
  if (!open) {
    trashDetailOpen.value = false
    trashDetail.value = null
  }
})
const trashPage = ref(1)
const trashPages = ref(1)
const trashTotal = ref(0)
const trashPageSize = ref(20)
const trashBusy = ref(false)
const trashSelected = ref<string[]>([])
const trashTitle = computed(() => locale.value === 'zh-CN' ? '回收站' : 'Trash')
const { formatFileSize } = useFileSize()

async function loadTrash(page = 1) {
  trashLoading.value = true
  trashLoadFailed.value = false
  trashSelected.value = []
  try {
    const data = await $fetch<ImageListResponse>('/api/images/trash', {
      credentials: 'include',
      query: { page, limit: trashPageSize.value }
    })
    trashItems.value = data.items
    trashPage.value = data.page
    trashPages.value = data.totalPages
    trashTotal.value = data.total
    trashPageSize.value = data.pageSize
  } catch (error: unknown) {
    trashLoadFailed.value = true
    handleAuthError(error)
    toast.add({ title: t('stats.loadFailed'), color: 'error' })
  } finally {
    trashLoading.value = false
  }
}

async function changeTrashPageSize(size: number) {
  if (trashBusy.value || trashLoading.value) return
  trashPageSize.value = size
  await loadTrash(1)
}

async function openTrash() {
  trashOpen.value = true
  await loadTrash()
}

function selectTrashPage() {
  trashSelected.value = trashSelected.value.length === trashItems.value.length ? [] : trashItems.value.map(item => item.key)
}

function selectTrash(key: string, value: boolean) {
  trashSelected.value = value
    ? [...new Set([...trashSelected.value, key])]
    : trashSelected.value.filter(item => item !== key)
}

const trashConfirmOpen = ref(false)
const trashConfirmKeys = ref<string[]>([])

function requestTrashPurge(keys: string[]) {
  if (!keys.length || trashBusy.value || trashLoading.value || trashLoadFailed.value) return
  trashConfirmKeys.value = [...keys]
  trashConfirmOpen.value = true
}

async function confirmTrashPurge() {
  await changeTrash(trashConfirmKeys.value, true)
  trashConfirmOpen.value = false
  trashConfirmKeys.value = []
}

async function changeTrash(keys: string[], purge: boolean) {
  if (!keys.length || trashBusy.value || trashLoading.value || trashLoadFailed.value) return
  trashBusy.value = true
  try {
    const result = await $fetch<{ success: boolean, remoteDeletePendingKeys?: string[] }>(purge ? '/api/images/trash' : '/api/images/trash/restore', {
      method: purge ? 'DELETE' : 'POST',
      credentials: 'include',
      body: { keys }
    })
    const pending = result.remoteDeletePendingKeys?.length ?? 0
    toast.add({
      title: pending ? (locale.value === 'zh-CN' ? `远端删除未完成：${pending} 张图片，请在存储 → 远端清理任务中查看` : `Remote deletion incomplete: ${pending} image(s). Check Storage → Remote cleanup tasks.`) : result.success ? (locale.value === 'zh-CN' ? '操作成功' : 'Completed') : (locale.value === 'zh-CN' ? '部分操作失败' : 'Some operations failed'),
      color: result.success && !pending ? 'success' : 'warning'
    })
    await Promise.all([loadTrash(trashPage.value), refreshStats(), reloadGallery()])
  } catch (error: unknown) {
    handleAuthError(error)
    toast.add({ title: t('stats.deleteFailed'), color: 'error' })
  } finally {
    trashBusy.value = false
  }
}

const currentUploadSource = ref('all')
const currentStorageBackend = ref('all')

const uploadSourceItems = computed(() => [
  { label: t('stats.filterSourceAll'), value: 'all' },
  { label: t('stats.sourceWeb'), value: 'web' },
  { label: t('stats.sourceApi'), value: 'api' }
])

const storageBackendItems = computed(() => [
  { label: t('stats.filterStorageAll'), value: 'all' },
  ...storageBackendOptions.value.map(backend => ({
    label: backend.name,
    value: backend.id
  }))
])

const selectedCount = computed(() => selectedKeys.value.size)

function onWindowScroll() {
  showScrollTop.value = window.scrollY > 400
}

function scrollToTop() {
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

async function fetchStats() {
  stats.value = await $fetch<StatsResponse>('/api/stats', {
    credentials: 'include',
    query: listQueryParams()
  })
}

async function refreshStats() {
  statsLoading.value = true
  try {
    await fetchStats()
  } catch (error: unknown) {
    handleAuthError(error)
    if (isAuthenticated.value) {
      toast.add({ title: t('stats.loadFailed'), color: 'error' })
    }
  } finally {
    statsLoading.value = false
  }
}

async function reloadGallery() {
  if (activeSearch.value) {
    await fetchSearch(galleryPage.value)
  } else {
    await fetchList(galleryPage.value)
  }
  await fetchTotal()
}

async function loadImageOrigin() {
  try {
    const data = await $fetch<{ env: { imageBaseUrl: string } }>('/api/user/api-token', {
      credentials: 'include'
    })
    imageOrigin.value = data.env.imageBaseUrl || window.location.origin
  } catch {
    imageOrigin.value = window.location.origin
  }
}

function randomLink() {
  const origin = (selectedCdn.value || imageOrigin.value || window.location.origin).replace(/\/$/, '')
  const url = new URL('/random', origin.endsWith('/') ? origin : origin + '/')
  if (activeUntaggedOnly.value) {
    url.searchParams.set('untagged', '1')
  } else if (activeTagIds.value.length) {
    const names = tagItems.value
      .filter(tag => activeTagIds.value.includes(tag.id))
      .map(tag => tag.name)
    if (names.length) {
      url.searchParams.set('tags', names.join(','))
      if (activeTagMode.value === 'and' && names.length > 1) {
        url.searchParams.set('tagMode', 'and')
      }
    }
  }
  return url.toString()
}

async function copyRandomLink() {
  try {
    if (!imageOrigin.value) await loadImageOrigin()
    await copyText(randomLink())
    toast.add({ title: t('stats.randomLinkCopied'), color: 'success' })
  } catch {
    toast.add({ title: t('stats.randomLinkFailed'), color: 'error' })
  }
}

async function refreshAll() {
  if (!isAuthenticated.value) return
  selectedKeys.value = new Set()
  statsLoading.value = true
  try {
    await Promise.all([
      fetchStats(),
      reloadGallery(),
      loadImageOrigin(),
      loadStorageBackendOptions(),
      fetchTags(),
      loadCdnRoutes()
    ])
    currentUploadSource.value = activeUploadSource.value
    currentStorageBackend.value = activeStorageBackend.value
  } catch (error: unknown) {
    handleAuthError(error)
    if (isAuthenticated.value) {
      toast.add({ title: t('stats.loadFailed'), color: 'error' })
    }
  } finally {
    statsLoading.value = false
  }
}

async function handleStorageBackendChange(backendId: string) {
  if (!isAuthenticated.value) return
  currentStorageBackend.value = backendId
  selectedKeys.value = new Set()
  try {
    await setActiveStorageBackend(backendId)
  } catch (error: unknown) {
    handleAuthError(error)
  }
}

async function handleUploadSourceChange(uploadSource: string) {
  if (!isAuthenticated.value) return
  currentUploadSource.value = uploadSource
  selectedKeys.value = new Set()
  try {
    await setActiveUploadSource(uploadSource)
  } catch (error: unknown) {
    handleAuthError(error)
  }
}

async function handleResetFilters() {
  if (!isAuthenticated.value) return
  selectedKeys.value = new Set()
  currentUploadSource.value = 'all'
  currentStorageBackend.value = 'all'
  try {
    await resetFilters()
    await fetchStats()
  } catch (error: unknown) {
    handleAuthError(error)
  }
}

async function handleTagIdsChange(tagIds: number[]) {
  if (!isAuthenticated.value) return
  selectedKeys.value = new Set()
  try {
    await setActiveTagFilter({ tagIds, untaggedOnly: false })
    await fetchStats()
  } catch (error: unknown) {
    handleAuthError(error)
  }
}

async function handleTagModeChange(tagMode: 'or' | 'and') {
  if (!isAuthenticated.value) return
  try {
    await setActiveTagFilter({ tagMode })
    await fetchStats()
  } catch (error: unknown) {
    handleAuthError(error)
  }
}

async function handleUntaggedOnlyChange(untaggedOnly: boolean) {
  if (!isAuthenticated.value) return
  selectedKeys.value = new Set()
  try {
    await setActiveTagFilter({ untaggedOnly, tagIds: [] })
    await fetchStats()
  } catch (error: unknown) {
    handleAuthError(error)
  }
}

async function handleTagFilterClick(tagId: number) {
  if (!isAuthenticated.value) return
  selectedKeys.value = new Set()
  try {
    await toggleTagFilter(tagId)
    await fetchStats()
  } catch (error: unknown) {
    handleAuthError(error)
  }
}

async function handleUntaggedFilterClick() {
  if (!isAuthenticated.value) return
  selectedKeys.value = new Set()
  try {
    await setActiveTagFilter({ untaggedOnly: true, tagIds: [] })
    await fetchStats()
  } catch (error: unknown) {
    handleAuthError(error)
  }
}

async function confirmBatchTags(tagIds: number[], action: 'add' | 'remove') {
  const keys = Array.from(selectedKeys.value)
  if (!keys.length || !tagIds.length) return
  try {
    await batchUpdateTags(keys, tagIds, action)
    batchTagOpen.value = false
    selectedKeys.value = new Set()
    toast.add({ title: t('tags.batchSuccess'), color: 'success' })
    await Promise.all([reloadGallery(), fetchStats(), fetchTags(true)])
  } catch (error: unknown) {
    handleAuthError(error)
    toast.add({
      title: getFetchErrorMessage(error, t('tags.batchFailed')),
      color: 'error'
    })
  }
}

function goToTagSettings() {
  void navigateTo({ path: '/settings', query: { tab: 'tags' } })
}

function updateSelectedKeys(keys: Set<string>) {
  selectedKeys.value = keys
}

async function handleSearch() {
  if (!isAuthenticated.value) return
  selectedKeys.value = new Set()
  try {
    await submitSearch()
  } catch (error: unknown) {
    handleAuthError(error)
  }
}

function requestDelete(key: string) {
  if (!isAuthenticated.value) return
  previewOpen.value = false
  previewImage.value = null
  deleteTargetKeys.value = [key]
  deleteModalOpen.value = true
}

function requestBatchDelete() {
  if (!isAuthenticated.value) return
  if (!selectedCount.value) {
    toast.add({ title: t('stats.selectFirst'), color: 'warning' })
    return
  }
  deleteTargetKeys.value = Array.from(selectedKeys.value)
  deleteModalOpen.value = true
}

function clearSelection() {
  selectedKeys.value = new Set()
}

async function confirmDelete() {
  const keys = [...deleteTargetKeys.value]
  if (!keys.length || !isAuthenticated.value) return

  batchDeleting.value = true
  for (const key of keys) {
    deletingKeys.value.add(key)
  }

  const deleted: string[] = []
  const failed: string[] = []

  try {
    const response = await $fetch<{
      deleted: string[]
      remoteDeletePendingKeys?: string[]
      failed: Array<{ key: string }>
    }>('/api/images/batch-delete', {
      method: 'POST',
      body: { keys }
    })
    deleted.push(...response.deleted)
    failed.push(...response.failed.map(item => item.key))

    if (deleted.length) {
      removeItems(deleted)
      for (const key of deleted) {
        selectedKeys.value.delete(key)
      }
      selectedKeys.value = new Set(selectedKeys.value)
      toast.add({
        title: response.remoteDeletePendingKeys?.length ? (locale.value === 'zh-CN' ? `已移除图库记录，${response.remoteDeletePendingKeys.length} 张远端图片尚未清理` : `Records removed; ${response.remoteDeletePendingKeys.length} remote images pending cleanup`) : t('stats.deleted', { n: deleted.length }),
        color: response.remoteDeletePendingKeys?.length ? 'warning' : 'success'
      })
      await refreshStats()
      await reloadGallery()
      if (items.value.length === 0 && galleryPage.value > 1) {
        await goToPage(galleryPage.value - 1)
      }
    }

    if (failed.length) {
      toast.add({
        title: t('stats.deletePartialFail', { n: failed.length }),
        color: 'error'
      })
    }

    deleteModalOpen.value = false
    deleteTargetKeys.value = []
  } catch (error: unknown) {
    handleAuthError(error)
    if (isAuthenticated.value) {
      toast.add({ title: t('stats.deleteFailed'), color: 'error' })
    }
  } finally {
    batchDeleting.value = false
    deletingKeys.value = new Set()
  }
}

async function handleGalleryPageChange(targetPage: number) {
  selectedKeys.value = new Set()
  previewOpen.value = false
  previewImage.value = null
  try {
    await goToPage(targetPage)
  } catch (error: unknown) {
    handleAuthError(error)
  }
}

async function handleGalleryPageSizeChange(size: number) {
  selectedKeys.value = new Set()
  previewOpen.value = false
  previewImage.value = null
  try {
    await setPageSize(size)
  } catch (error: unknown) {
    handleAuthError(error)
  }
}

function openPreview(image: ImageItem) {
  previewImage.value = image
  previewOpen.value = true
}

function requestPreviewDelete() {
  if (!previewImage.value) return
  requestDelete(previewImage.value.key)
}

onMounted(async () => {
  window.addEventListener('scroll', onWindowScroll, { passive: true })
  const status = await fetchStatus()
  if (!status.initialized) {
    await navigateTo('/setup')
    return
  }
  await checkSession()
  if (isAuthenticated.value) {
    await refreshAll()
  }
})

onUnmounted(() => {
  window.removeEventListener('scroll', onWindowScroll)
})

watch(isAuthenticated, async (authed, prev) => {
  if (authed && prev === false) {
    await nextTick()
    await refreshAll()
  } else if (!authed) {
    stats.value = null
    items.value = []
    selectedKeys.value = new Set()
  }
})
</script>

<template>
  <div class="min-h-screen">
    <div
      v-if="isChecking"
      class="flex min-h-screen items-center justify-center"
    >
      <div class="flex flex-col items-center gap-3 text-muted">
        <UIcon
          name="i-lucide-loader-circle"
          class="size-8 animate-spin"
        />
        <p class="text-sm">
          {{ t('common.loadingSession') }}
        </p>
      </div>
    </div>

    <AdminLoginGate v-else-if="!isAuthenticated" />

    <AppShell v-else>
      <div class="flex items-start justify-between gap-3">
        <div class="min-w-0">
          <h1 class="text-2xl font-semibold tracking-tight">
            {{ t('stats.title') }}
          </h1>
          <p class="text-sm text-muted">
            {{ t('stats.subtitle') }}
          </p>
        </div>

        <div class="flex shrink-0 items-center gap-2">
          <UButton
            v-if="stats?.trashSupported"
            icon="i-lucide-trash-2"
            variant="outline"
            color="neutral"
            size="sm"
            :label="trashTitle"
            data-testid="open-trash"
            @click="openTrash"
          />
          <UButton
            icon="i-lucide-refresh-cw"
            variant="ghost"
            color="neutral"
            size="sm"
            class="mt-0.5 shrink-0"
            :aria-label="t('common.refresh')"
            :loading="pageRefreshing"
            @click="refreshAll"
          />
        </div>
      </div>

      <GalleryStatsOverview
        :stats="stats"
        :loading="statsLoading"
      />

      <section class="space-y-3">
        <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
          <GallerySelectionBar
            :items="items"
            :selected-keys="selectedKeys"
            @update:selected-keys="updateSelectedKeys"
            @clear="clearSelection"
          />

          <GalleryFilterBar
            v-model:search-query="searchQuery"
            :storage-backend="currentStorageBackend"
            :storage-backend-items="storageBackendItems"
            :upload-source="currentUploadSource"
            :upload-source-items="uploadSourceItems"
            :tag-ids="activeTagIds"
            :tag-mode="activeTagMode"
            :untagged-only="activeUntaggedOnly"
            :tags="tagItems"
            :view-mode="viewMode"
            :selected-count="selectedCount"
            :loading="galleryLoading"
            :show-batch-delete="true"
            :show-batch-tags="selectedCount > 0"
            @update:storage-backend="handleStorageBackendChange"
            @update:upload-source="handleUploadSourceChange"
            @update:tag-ids="handleTagIdsChange"
            @update:tag-mode="handleTagModeChange"
            @update:untagged-only="handleUntaggedOnlyChange"
            @update:view-mode="viewMode = $event"
            @search="handleSearch"
            @reset="handleResetFilters"
            @batch-delete="requestBatchDelete"
            @batch-tags="batchTagOpen = true"
            @manage-tags="goToTagSettings"
            @copy-random="copyRandomLink"
          />
        </div>

        <div
          v-if="galleryLoading"
          :class="viewMode === 'grid'
            ? 'grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5'
            : 'space-y-2'"
        >
          <USkeleton
            v-for="n in 10"
            :key="n"
            :class="viewMode === 'grid' ? 'aspect-[4/3] rounded-lg' : 'h-16 rounded-lg'"
          />
        </div>

        <ImageGrid
          v-else-if="viewMode === 'grid'"
          gallery
          :show-key="false"
          show-storage
          show-tags
          :items="items"
          :selected-keys="selectedKeys"
          :selectable="true"
          :allow-delete="true"
          @update:selected-keys="updateSelectedKeys"
          @preview="openPreview"
          @delete="(image) => requestDelete(image.key)"
          @tag-click="handleTagFilterClick"
          @untagged-click="handleUntaggedFilterClick"
        />

        <GalleryImageList
          v-else
          show-storage
          show-tags
          :items="items"
          :selected-keys="selectedKeys"
          :selectable="true"
          :show-delete="true"
          @update:selected-keys="updateSelectedKeys"
          @preview="openPreview"
          @delete="(image) => requestDelete(image.key)"
          @tag-click="handleTagFilterClick"
          @untagged-click="handleUntaggedFilterClick"
        />

        <ImagePreviewModal
          v-model:open="previewOpen"
          :image="previewImage"
          show-storage
          show-tags
          :deleting="previewImage ? deletingKeys.has(previewImage.key) : false"
          :allow-delete="true"
          @delete="requestPreviewDelete"
          @changed="reloadGallery"
        />

        <PaginationBar
          v-if="!galleryLoading && galleryTotal > 0"
          :page="galleryPage"
          :total-pages="galleryTotalPages"
          :total="galleryTotal"
          :page-size="galleryPageSize"
          :unit="t('common.imagesUnit')"
          :loading="galleryLoading"
          @update:page="handleGalleryPageChange"
          @update:page-size="handleGalleryPageSizeChange"
        />
      </section>

      <DeleteConfirmModal
        v-model:open="deleteModalOpen"
        :count="deleteTargetKeys.length"
        :loading="batchDeleting"
        :soft-delete="stats?.trashEnabled"
        :retention-days="stats?.trashRetentionDays"
        @confirm="confirmDelete"
      />

      <UModal
        v-model:open="trashOpen"
        :title="trashTitle"
        :description="locale === 'zh-CN' ? '已删除图片的直链暂时失效，可在清理前恢复。' : 'Deleted image links are inactive until restored or purged.'"
        :ui="{ content: 'sm:max-w-5xl' }"
      >
        <template #body>
          <div
            class="space-y-4"
            data-testid="trash-dialog"
          >
            <div
              v-if="trashLoading"
              class="flex items-center justify-center gap-2 py-10 text-sm text-muted"
            >
              <UIcon
                name="i-lucide-loader-circle"
                class="size-5 animate-spin"
              />
              {{ locale === 'zh-CN' ? '正在加载…' : 'Loading…' }}
            </div>
            <div
              v-else-if="trashLoadFailed"
              class="space-y-3 py-10 text-center"
            >
              <p class="text-sm text-muted">
                {{ locale === 'zh-CN' ? '回收站加载失败' : 'Failed to load trash' }}
              </p>
              <UButton
                color="neutral"
                variant="outline"
                :label="locale === 'zh-CN' ? '重新加载' : 'Retry'"
                @click="loadTrash(trashPage)"
              />
            </div>
            <div
              v-else-if="!trashItems.length"
              class="flex flex-col items-center gap-3 px-4 py-10 text-center"
              data-testid="trash-empty"
            >
              <span class="flex size-14 items-center justify-center rounded-full bg-elevated text-muted">
                <UIcon
                  name="i-lucide-trash-2"
                  class="size-7"
                />
              </span>
              <p class="font-medium text-highlighted">
                {{ locale === 'zh-CN' ? '回收站为空' : 'Trash is empty' }}
              </p>
              <p class="text-sm text-muted">
                {{ locale === 'zh-CN' ? '已删除的图片会在这里显示。' : 'Deleted images will appear here.' }}
              </p>
            </div>
            <template v-else>
              <div class="flex flex-wrap items-center justify-between gap-3">
                <div class="flex items-center gap-3 text-sm text-muted">
                  <UCheckbox
                    :model-value="trashSelected.length === trashItems.length"
                    :disabled="trashBusy"
                    :label="locale === 'zh-CN' ? '全选本页' : 'Select page'"
                    @update:model-value="selectTrashPage"
                  />
                  <span>{{ locale === 'zh-CN' ? `已选 ${trashSelected.length} 张` : `${trashSelected.length} selected` }}</span>
                </div>
                <div class="flex flex-wrap items-center gap-2">
                  <UButton
                    size="sm"
                    icon="i-lucide-undo-2"
                    color="neutral"
                    variant="outline"
                    :disabled="trashBusy || !trashSelected.length"
                    :label="locale === 'zh-CN' ? '恢复选中' : 'Restore selected'"
                    @click="changeTrash(trashSelected, false)"
                  />
                  <UButton
                    size="sm"
                    icon="i-lucide-trash-2"
                    color="error"
                    variant="soft"
                    :disabled="trashBusy || !trashSelected.length"
                    :label="locale === 'zh-CN' ? '彻底删除' : 'Delete permanently'"
                    @click="requestTrashPurge(trashSelected)"
                  />
                </div>
              </div>
              <div class="divide-y divide-default rounded-lg border border-default px-3">
                <div
                  v-for="item in trashItems"
                  :key="item.key"
                  class="flex flex-wrap items-center gap-3 py-3"
                >
                  <UCheckbox
                    :model-value="trashSelected.includes(item.key)"
                    :disabled="trashBusy"
                    :aria-label="item.displayName || item.originalName"
                    @update:model-value="selectTrash(item.key, $event === true)"
                  />
                  <div class="relative size-20 shrink-0 overflow-hidden rounded-lg border border-default bg-muted">
                    <ResilientImage
                      :src="trashPreviewUrl(item, true)"
                      :fallback="trashPreviewUrl(item)"
                      :alt="item.originalName"
                      previewable
                      @preview="showTrashDetail(item)"
                    />
                  </div>
                  <div class="min-w-0 flex-1">
                    <p class="truncate text-sm font-medium">
                      {{ item.displayName || item.originalName }}
                    </p>
                    <p class="text-xs text-muted">
                      {{ formatFileSize(item.size) }} · {{ item.storage?.name || "—" }}<span v-if="item.owner"> · {{ item.owner.username }}</span>
                    </p>
                    <p
                      v-if="item.deletedAt"
                      class="text-xs text-muted"
                    >
                      {{ locale === 'zh-CN' ? '删除于 ' : 'Deleted ' }}{{ new Date(item.deletedAt).toLocaleString(locale) }}
                    </p>
                    <p
                      v-if="item.purgeAt"
                      class="text-xs text-muted"
                    >
                      {{ locale === 'zh-CN' ? '计划清理：' : 'Scheduled purge: ' }}{{ new Date(item.purgeAt).toLocaleString(locale) }} · {{ locale === 'zh-CN' ? `剩余 ${remainingTrashDays(item)} 天` : `${remainingTrashDays(item)} days left` }}
                    </p>
                  </div>
                  <div class="flex shrink-0 items-center gap-1">
                    <UButton
                      icon="i-lucide-info"
                      size="sm"
                      color="neutral"
                      variant="ghost"
                      :aria-label="locale === 'zh-CN' ? '查看图片详情' : 'Image details'"
                      :title="locale === 'zh-CN' ? '查看图片详情' : 'Image details'"
                      @click="showTrashDetail(item)"
                    />
                    <UButton
                      data-testid="trash-restore-item"
                      icon="i-lucide-undo-2"
                      size="sm"
                      color="neutral"
                      variant="ghost"
                      :disabled="trashBusy"
                      :title="locale === 'zh-CN' ? '恢复' : 'Restore'"
                      :aria-label="locale === 'zh-CN' ? '恢复' : 'Restore'"
                      @click="changeTrash([item.key], false)"
                    />
                    <UButton
                      icon="i-lucide-trash-2"
                      size="sm"
                      color="error"
                      variant="ghost"
                      :disabled="trashBusy"
                      :title="locale === 'zh-CN' ? '彻底删除' : 'Delete permanently'"
                      :aria-label="locale === 'zh-CN' ? '彻底删除' : 'Delete permanently'"
                      @click="requestTrashPurge([item.key])"
                    />
                  </div>
                </div>
              </div>
              <PaginationBar
                data-testid="trash-pagination"
                :page="trashPage"
                :total-pages="trashPages"
                :total="trashTotal"
                :page-size="trashPageSize"
                :unit="locale === 'zh-CN' ? '张图片' : 'images'"
                :loading="trashBusy || trashLoading"
                hide-single-page
                @update:page="loadTrash"
                @update:page-size="changeTrashPageSize"
              />
            </template>
          </div>
        </template>
      </UModal>

      <UModal
        v-model:open="trashDetailOpen"
        :title="locale === 'zh-CN' ? '回收站图片详情' : 'Trash image details'"
        :ui="{ content: 'sm:max-w-4xl' }"
      >
        <template #body>
          <div v-if="trashDetail" class="grid min-w-0 gap-5 md:grid-cols-2">
            <div class="h-72 overflow-hidden rounded-xl border border-default bg-muted">
              <ResilientImage
                :src="trashPreviewUrl(trashDetail)"
                :alt="trashDetail.originalName"
                :lazy="false"
                contain
              />
            </div>
            <div class="min-w-0 space-y-3 text-sm">
              <h3 class="break-all font-semibold">
                {{ trashDetail.displayName || trashDetail.originalName }}
              </h3>
              <dl class="space-y-2">
                <div class="flex justify-between gap-2">
                  <dt>
                    {{ locale === 'zh-CN' ? '大小' : 'Size' }}
                  </dt>
                  <dd>
                    {{ formatFileSize(trashDetail.size) }}
                  </dd>
                </div>
                <div class="flex justify-between gap-2">
                  <dt>
                    {{ locale === 'zh-CN' ? '尺寸' : 'Dimensions' }}
                  </dt>
                  <dd>
                    {{ trashDetail.width || '—' }} × {{ trashDetail.height || '—' }}
                  </dd>
                </div>
                <div class="flex justify-between gap-2">
                  <dt>
                    {{ locale === 'zh-CN' ? '格式' : 'Format' }}
                  </dt>
                  <dd>
                    {{ trashDetail.contentType }}
                  </dd>
                </div>
                <div class="flex justify-between gap-2">
                  <dt>
                    {{ locale === 'zh-CN' ? '存储' : 'Storage' }}
                  </dt>
                  <dd>
                    {{ trashDetail.storage?.name || '—' }}
                  </dd>
                </div>
                <div class="flex justify-between gap-2">
                  <dt>
                    {{ locale === 'zh-CN' ? '上传时间' : 'Uploaded' }}
                  </dt>
                  <dd>
                    {{ new Date(trashDetail.uploadedAt).toLocaleString(locale) }}
                  </dd>
                </div>
                <div v-if="trashDetail.deletedAt" class="flex justify-between gap-2">
                  <dt>
                    {{ locale === 'zh-CN' ? '删除时间' : 'Deleted' }}
                  </dt>
                  <dd>
                    {{ new Date(trashDetail.deletedAt).toLocaleString(locale) }}
                  </dd>
                </div>
                <div v-if="trashDetail.purgeAt" class="flex justify-between gap-2">
                  <dt>
                    {{ locale === 'zh-CN' ? '计划清理' : 'Scheduled purge' }}
                  </dt>
                  <dd>
                    {{ new Date(trashDetail.purgeAt).toLocaleString(locale) }}
                  </dd>
                </div>
              </dl>
              <p class="rounded-lg bg-muted p-3 text-xs text-muted">
                {{ locale === 'zh-CN' ? '仅登录用户可预览，公开直链在恢复前不可用。' : 'Private preview only; public links remain inactive until restored.' }}
              </p>
            </div>
          </div>
        </template>
      </UModal>

      <DeleteConfirmModal
        v-model:open="trashConfirmOpen"
        :count="trashConfirmKeys.length"
        :loading="trashBusy"
        permanent
        @confirm="confirmTrashPurge"
      />

      <BatchTagModal
        v-model:open="batchTagOpen"
        :tags="tagItems"
        :selected-count="selectedCount"
        @confirm="confirmBatchTags"
      />

      <UButton
        v-show="showScrollTop"
        icon="i-lucide-arrow-up"
        :aria-label="t('stats.scrollTop')"
        color="primary"
        class="fixed bottom-6 right-6 z-50 shadow-lg"
        size="lg"
        @click="scrollToTop"
      />
    </AppShell>
  </div>
</template>
