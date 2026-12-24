import type { CompressionReport, UploadProgressItem, UploadResponse } from '~/types/image'
import type { ClientCompressionMode } from './useClipboardImage'
import { prepareFileForUpload } from './useClipboardImage'

interface UploadPolicy {
  maxFileSizeMb: number
  allowedMimeTypes: string[]
  freeBytes: number | null
  compressionMode: string
  deduplicateImages: boolean
}

export function useImageUpload() {
  const toast = useToast()
  const { t, locale } = useI18n()
  const { compressEnabled, clientWebpQuality, clientCompressionMode, clientMaxWidth, lastTagIds } = useUploadPreferences()
  const { items: tagItems } = useTags()
  const uploading = ref(false)
  const progressItems = ref<UploadProgressItem[]>([])
  const lastUploadResult = ref<UploadResponse | null>(null)
  const backendId = useState<string>('upload-backend-id', () => '')
  const policy = useState<UploadPolicy | null>('go-upload-policy', () => null)
  const jobs: Array<{ file: File, backend: string, tags: string[], compress: boolean, quality: number, mode: ClientCompressionMode, maxWidth: number, prepared?: File }> = []

  const awaitingConfirmation = ref(false)
  let confirmUpload: ((approved: boolean) => void) | null = null
  function confirmPreparation(approved: boolean) {
    const resolve = confirmUpload
    confirmUpload = null
    awaitingConfirmation.value = false
    resolve?.(approved)
  }

  let generation = 0
  let activeRequest: XMLHttpRequest | null = null

  async function loadPolicy() {
    const current = generation
    try {
      const result = await $fetch<UploadPolicy>('/api/user/upload-policy')
      if (current === generation) policy.value = result
    } catch {
      if (current === generation) policy.value = null
    }
  }

  function send(form: FormData, onProgress: (n: number) => void): Promise<UploadResponse> {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest()
      activeRequest = xhr
      xhr.onloadend = () => {
        if (activeRequest === xhr) activeRequest = null
      }
      xhr.onabort = () => reject(new Error(t('upload.uploadFailed')))
      xhr.open('POST', '/api/images/upload')
      xhr.withCredentials = true
      xhr.timeout = 180000
      xhr.upload.onprogress = (event) => {
        if (event.lengthComputable) onProgress(Math.min(99, Math.round(event.loaded / event.total * 100)))
      }
      xhr.onload = () => {
        try {
          const data = JSON.parse(xhr.responseText)
          if (Array.isArray(data.items) && Array.isArray(data.errors)) resolve(data)
          else reject(new Error(data.error?.message || t('upload.uploadFailed')))
        } catch {
          reject(new Error(t('upload.uploadFailed')))
        }
      }
      xhr.onerror = xhr.ontimeout = () => reject(new Error(t('upload.uploadFailed')))
      xhr.send(form)
    })
  }

  async function run(indices: number[]) {
    const current = generation
    uploading.value = true
    const result: UploadResponse = { success: true, items: [], errors: [] }
    try {
      await loadPolicy()
      if (current !== generation) return
      let review = false
      for (const index of indices) {
        const job = jobs[index]
        const item = progressItems.value[index]
        if (!job || !item || job.prepared) continue
        item.status = 'preparing'
        const p = policy.value
        const reason: CompressionReport['reason'] | undefined = !p ? 'policy-unavailable' : p.compressionMode !== 'original' ? 'server-policy' : !p.allowedMimeTypes.includes('image/webp') ? 'webp-disabled' : undefined
        const prepared = await prepareFileForUpload(job.file, {
          enabled: job.compress,
          quality: job.quality,
          mode: job.mode,
          maxWidth: job.maxWidth,
          skipReason: reason
        })
        if (current !== generation) return
        job.prepared = prepared.file
        item.compression = prepared.report
        item.status = 'pending'
        review ||= job.compress && !reason && (job.file.type === 'image/jpeg' || job.file.type === 'image/png')
      }
      if (review) {
        awaitingConfirmation.value = true
        const approved = await new Promise<boolean>((resolve) => {
          confirmUpload = resolve
        })
        if (current !== generation) return
        if (!approved) {
          jobs.splice(0)
          progressItems.value = []
          return
        }
        // Re-read policy after confirmation; server-side processing remains authoritative.
        await loadPolicy()
        if (current !== generation) return
        if (!policy.value || policy.value.compressionMode !== 'original' || !policy.value.allowedMimeTypes.includes('image/webp')) {
          // The user approved the displayed files, not a different processing policy.
          // Stop rather than silently sending originals under a changed policy.
          for (const index of indices) {
            const item = progressItems.value[index]
            if (!item) continue
            item.status = 'error'
            item.error = locale.value === 'zh-CN' ? '上传策略已变化，请重新选择图片。' : 'Upload policy changed; select the images again.'
          }
          return
        }
      }
      for (const index of indices) {
        if (current !== generation) return
        const job = jobs[index]
        if (!job) continue
        const item = progressItems.value[index]
        if (!item) continue
        item.status = 'pending'
        item.progress = 0
        delete item.error
        try {
          const file = job.prepared ?? job.file
          const p = policy.value
          if (file !== job.file && (!p || p.compressionMode !== 'original' || !p.allowedMimeTypes.includes('image/webp'))) {
            throw new Error(locale.value === 'zh-CN' ? '上传策略已变化，请重新选择图片。' : 'Upload policy changed; select the images again.')
          }
          const mime = file.type === 'image/vnd.microsoft.icon' ? 'image/x-icon' : file.type
          if (p && file.size > p.maxFileSizeMb * 1024 * 1024) throw new Error(t('upload.uploadFailed') + ': ' + p.maxFileSizeMb + ' MiB')
          if (p && mime && !p.allowedMimeTypes.includes(mime)) throw new Error(locale.value === 'zh-CN' ? '服务器不允许此格式' : 'File format not allowed')
          // Final quota checks are server-side because deduplication/compression can change usage.
          const form = new FormData()
          form.append('files', file, file.name)
          if (job.backend) form.append('backendId', job.backend)
          if (job.tags.length) form.append('tagNames', JSON.stringify(job.tags))
          item.status = 'uploading'
          const response = await send(form, (n) => {
            item.progress = n
          })
          if (current !== generation) return
          if (!response.items.length || response.errors.length) {
            const failure = response.errors[0]?.error
            throw new Error(failure?.code === 'IMAGE_RESOURCE_LIMIT' ? t('upload.imageResourceLimit') : failure?.message || t('upload.uploadFailed'))
          }
          result.items.push(...response.items)
          item.status = 'success'
          item.progress = 100
        } catch (error) {
          if (current !== generation) return
          item.status = 'error'
          item.error = error instanceof Error ? error.message : t('upload.uploadFailed')
          result.errors.push({ name: job.file.name, error: { code: 'UPLOAD_FAILED', message: item.error } })
        }
      }
      if (current !== generation) return
      result.success = result.errors.length === 0
      lastUploadResult.value = result
      if (result.items.length) toast.add({ title: t('upload.uploadSuccess', { n: result.items.length }), color: 'success' })
      if (result.errors.length) toast.add({ title: t('upload.uploadPartialFail', { n: result.errors.length }), color: 'warning' })
      await loadPolicy()
      if (current === generation) return result
    } finally {
      if (current === generation) uploading.value = false
    }
  }

  async function uploadFiles(files: File[], options?: { notify?: boolean, tagIds?: number[] }) {
    if (uploading.value) return
    if (!files.length || files.length > 10) {
      toast.add({ title: t('upload.maxFiles', { n: 10 }), color: 'warning' })
      return
    }
    const ids = options?.tagIds ?? lastTagIds.value
    const tags = ids.map(id => tagItems.value.find(tag => tag.id === id)?.name).filter((name): name is string => Boolean(name))
    lastTagIds.value = ids
    jobs.splice(0, jobs.length, ...files.map(file => ({ file, tags, backend: backendId.value, compress: compressEnabled.value, quality: clientWebpQuality.value / 100, mode: clientCompressionMode.value, maxWidth: clientMaxWidth.value })))
    progressItems.value = files.map(file => ({ name: file.name, status: 'pending', progress: 0 }))
    return run(files.map((_, i) => i))
  }

  function resetUploads() {
    generation++
    confirmPreparation(false)
    activeRequest?.abort()
    activeRequest = null
    uploading.value = false
    jobs.splice(0)
    progressItems.value = []
    lastUploadResult.value = null
    backendId.value = ''
    policy.value = null
  }

  async function retryFile(index: number) {
    if (uploading.value || progressItems.value[index]?.status !== 'error') return
    return run([index])
  }

  onScopeDispose(resetUploads)

  return { uploading, awaitingConfirmation, confirmPreparation, progressItems, lastUploadResult, uploadFiles, retryFile, loadPolicy, policy, resetUploads }
}
