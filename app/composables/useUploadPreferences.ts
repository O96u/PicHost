const STORAGE_KEY = 'pichost.upload-preferences'

export type CopyFormat = 'url' | 'markdown' | 'html' | 'bbcode'

export interface UploadPreferences {
  compressEnabled: boolean
  autoCopyMarkdown: boolean
  copyFormat: CopyFormat
  clientWebpQuality: number
  clientCompressionMode: 'lossy' | 'lossless'
  clientMaxWidth: number
  lastTagIds: number[]
}

const DEFAULTS: UploadPreferences = {
  compressEnabled: false,
  autoCopyMarkdown: false,
  copyFormat: 'markdown',
  clientWebpQuality: 80,
  clientCompressionMode: 'lossy',
  clientMaxWidth: 0,
  lastTagIds: []
}

function clampQuality(value: unknown): number {
  const num = Number(value)
  if (!Number.isFinite(num)) return DEFAULTS.clientWebpQuality
  return Math.min(100, Math.max(1, Math.round(num)))
}

function isCopyFormat(value: unknown): value is CopyFormat {
  return value === 'url' || value === 'markdown' || value === 'html' || value === 'bbcode'
}

function readStored(): UploadPreferences {
  if (import.meta.server) return { ...DEFAULTS }

  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return { ...DEFAULTS }
    const parsed = JSON.parse(raw) as Partial<UploadPreferences>
    return {
      compressEnabled: parsed.compressEnabled === true,
      autoCopyMarkdown: parsed.autoCopyMarkdown === true,
      copyFormat: isCopyFormat(parsed.copyFormat) ? parsed.copyFormat : DEFAULTS.copyFormat,
      clientWebpQuality: clampQuality(parsed.clientWebpQuality),
      clientCompressionMode: parsed.clientCompressionMode === 'lossless' ? 'lossless' : 'lossy',
      clientMaxWidth: [0, 1280, 1920, 2560, 3840].includes(parsed.clientMaxWidth ?? 0) ? parsed.clientMaxWidth ?? 0 : 0,
      // Tag IDs are account data, not device-wide preferences.
      lastTagIds: []
    }
  } catch {
    return { ...DEFAULTS }
  }
}

function writeStored(prefs: Omit<UploadPreferences, 'lastTagIds'>) {
  if (import.meta.server) return
  localStorage.setItem(STORAGE_KEY, JSON.stringify(prefs))
}

export function useUploadPreferences() {
  const compressEnabled = useState('upload-pref-compress', () => DEFAULTS.compressEnabled)
  const autoCopyMarkdown = useState('upload-pref-auto-md', () => DEFAULTS.autoCopyMarkdown)
  const copyFormat = useState<CopyFormat>('upload-pref-copy-format', () => DEFAULTS.copyFormat)
  const clientWebpQuality = useState('upload-pref-webp-quality', () => DEFAULTS.clientWebpQuality)
  const clientCompressionMode = useState<'lossy' | 'lossless'>('upload-pref-compression-mode', () => DEFAULTS.clientCompressionMode)
  const clientMaxWidth = useState('upload-pref-max-width', () => DEFAULTS.clientMaxWidth)
  const lastTagIds = useState<number[]>('upload-pref-last-tag-ids', () => DEFAULTS.lastTagIds)
  const loaded = useState('upload-pref-loaded', () => false)

  function loadPreferences() {
    const stored = readStored()
    compressEnabled.value = stored.compressEnabled
    autoCopyMarkdown.value = stored.autoCopyMarkdown
    copyFormat.value = stored.copyFormat
    clientWebpQuality.value = stored.clientWebpQuality
    clientCompressionMode.value = stored.clientCompressionMode
    clientMaxWidth.value = stored.clientMaxWidth
    loaded.value = true
  }

  if (import.meta.client && !loaded.value) {
    loadPreferences()
  }

  function savePreferences() {
    writeStored({
      compressEnabled: compressEnabled.value,
      autoCopyMarkdown: autoCopyMarkdown.value,
      copyFormat: copyFormat.value,
      clientWebpQuality: clampQuality(clientWebpQuality.value),
      clientCompressionMode: clientCompressionMode.value,
      clientMaxWidth: clientMaxWidth.value
    })
  }

  function resetToDefaults() {
    compressEnabled.value = DEFAULTS.compressEnabled
    autoCopyMarkdown.value = DEFAULTS.autoCopyMarkdown
    copyFormat.value = DEFAULTS.copyFormat
    clientWebpQuality.value = DEFAULTS.clientWebpQuality
    clientCompressionMode.value = DEFAULTS.clientCompressionMode
    clientMaxWidth.value = DEFAULTS.clientMaxWidth
    savePreferences()
  }

  watch([compressEnabled, autoCopyMarkdown, copyFormat, clientWebpQuality, clientCompressionMode, clientMaxWidth], () => {
    if (loaded.value) {
      savePreferences()
    }
  })

  return {
    compressEnabled,
    autoCopyMarkdown,
    copyFormat,
    clientWebpQuality,
    clientCompressionMode,
    clientMaxWidth,
    lastTagIds,
    loaded,
    loadPreferences,
    savePreferences,
    resetToDefaults
  }
}
