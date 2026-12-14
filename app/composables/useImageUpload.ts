import type { UploadProgressItem, UploadResponse } from '~/types/image'
import { prepareFilesForUpload } from './useClipboardImage'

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
  const { compressEnabled, clientWebpQuality, lastTagIds } = useUploadPreferences()
  const { items: tagItems } = useTags()
  const uploading = ref(false)
  const progressItems = ref<UploadProgressItem[]>([])
  const lastUploadResult = ref<UploadResponse | null>(null)
  const backendId = useState<string>('upload-backend-id', () => '')
  const policy = useState<UploadPolicy | null>('go-upload-policy', () => null)
  const jobs: Array<{ file: File, backend: string, tags: string[], compress: boolean, quality: number }> = []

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
          const [file] = await prepareFilesForUpload([job.file], {
            enabled: job.compress,
            quality: job.quality
          })
          if (current !== generation) return
          if (!file) throw new Error(t('upload.uploadFailed'))
          const p = policy.value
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
          if (!response.items.length || response.errors.length) throw new Error(response.errors[0]?.error.message || t('upload.uploadFailed'))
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
    jobs.splice(0, jobs.length, ...files.map(file => ({ file, tags, backend: backendId.value, compress: compressEnabled.value, quality: clientWebpQuality.value / 100 })))
    progressItems.value = files.map(file => ({ name: file.name, status: 'pending', progress: 0 }))
    return run(files.map((_, i) => i))
  }

  function resetUploads() {
    generation++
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

  return { uploading, progressItems, lastUploadResult, uploadFiles, retryFile, loadPolicy, policy, resetUploads }
}
