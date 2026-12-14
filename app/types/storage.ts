export type ServingMode = 'proxy' | 'public'

export interface StorageCapacity {
  totalBytes: number | null
  usedBytes: number
  freeBytes: number | null
  percent: number | null
  source: 'disk' | 'quota' | 'unknown'
  warning?: 'normal' | 'warning' | 'critical' | 'full' | 'unknown'
  diskTotalBytes?: number
  diskFreeBytes?: number
}

export interface StorageBackendItem {
  id: string
  name: string
  type: 'local' | 's3' | 'telegram'
  config: {
    endpoint?: string
    region?: string
    bucket?: string
    prefix?: string
    forcePathStyle?: boolean
    chatId?: string
    apiProxyUrl?: string
  }
  secretsMasked: {
    accessKeyId?: string
    secretAccessKey?: string
    botToken?: string
  }
  servingMode: ServingMode
  publicUrl: string
  quotaBytes: number | null
  enabled: boolean
  isDefault: boolean
  usage: { count: number, bytes: number }
  capacity: StorageCapacity
  verification?: { ok: boolean, message: string, checkedAt: string, checks: Record<string, boolean> } | null
  health?: { status: 'healthy' | 'unhealthy' | 'unknown', latencyMs: number | null, checkedAt: string | null }
}

export interface StorageListResponse {
  backends: StorageBackendItem[]
  activeBackendId: string
  envOverride: boolean
}
