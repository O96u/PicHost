export type BackupJobType = 'full_export' | 'full_restore' | 'backend_sync' | 'storage_audit' | 'database_check' | 'backup_remote'
export type BackupJobStatus = 'pending' | 'running' | 'done' | 'failed'

export interface BackupJobItem {
  id: string
  type: BackupJobType
  status: BackupJobStatus
  progress: number
  total: number
  message: string
  payload: Record<string, unknown>
  outputPath: string | null
  archiveName: string | null
  downloadable: boolean
  error: string | null
  createdAt: string
  finishedAt: string | null
}

export interface BackupEstimate {
  scope?: 'images-and-index'
  imageCount: number
  imageBytes: number
  databaseBytes: number
  totalBytes: number
}

export interface BackupPackageItem {
  name: string
  bytes: number
  modifiedAt: string
}

export interface BackupRestorePreview {
  scope?: 'images-and-index'
  missingOwners?: number
  targetBackendId?: string
  imageCount: number
  imageBytes: number
  newImages: number
  conflictingImages: number
  formatVersion: number
  appVersion: string
  createdAt: string
}

export interface BackendSyncPreview {
  imageCount: number
  imageBytes: number
  fromBackendId: string
  toBackendId: string
}

export interface SyncDraft {
  fromBackendId: string
  toBackendId: string
}
