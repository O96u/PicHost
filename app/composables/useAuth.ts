import type { LoginVerificationPayload } from '~/types/auth'

export type AuthStatus = 'checking' | 'authenticated' | 'unauthenticated'

export type UserRole = 'admin' | 'user'

export interface AuthUser {
  id: number
  username: string
  role: UserRole
}

export interface LoginVerificationPublicConfig {
  method: 'slider' | 'turnstile' | 'cap' | 'none'
  turnstileSiteKey?: string
  capApiEndpoint?: string
}

export interface AuthStatusResponse {
  initialized: boolean
  allowRegistration: boolean
  loginVerification: LoginVerificationPublicConfig
  user: AuthUser | null
}

export function isUnauthorizedError(error: unknown): boolean {
  return typeof error === 'object'
    && error !== null
    && 'statusCode' in error
    && (error as { statusCode: number }).statusCode === 401
}

export const AUTH_USERNAME_PATTERN = /^[a-zA-Z0-9_]{3,32}$/
export const AUTH_MIN_PASSWORD_LENGTH = 8

export type AuthValidationErrorKey = 'invalidUsername' | 'invalidPassword'

export function validateAuthInput(username: string, password: string): AuthValidationErrorKey | null {
  const trimmed = username.trim()
  if (!AUTH_USERNAME_PATTERN.test(trimmed)) {
    return 'invalidUsername'
  }
  if (password.length < AUTH_MIN_PASSWORD_LENGTH) {
    return 'invalidPassword'
  }
  return null
}

export function getFetchErrorMessage(error: unknown, fallback: string): string {
  if (!error || typeof error !== 'object') return fallback

  const e = error as {
    data?: {
      message?: string
      error?: { message?: string }
      data?: { error?: { message?: string } }
    }
    statusMessage?: string
    message?: string
  }

  const nested = e.data?.data?.error?.message
    ?? e.data?.error?.message
    ?? e.data?.message
  if (nested) return nested

  if (e.statusMessage && e.statusMessage !== 'Bad Request') {
    return e.statusMessage
  }

  return fallback
}

export type AuthActionResult = { ok: true } | { ok: false, error: string }

export type { LoginVerificationPayload }

function buildVerificationBody(verification: LoginVerificationPayload): Record<string, unknown> {
  if (verification.method === 'none') return {}
  if (verification.method === 'slider') {
    return {
      captchaId: verification.captchaId,
      captchaPosition: verification.captchaPosition
    }
  }
  if (verification.method === 'turnstile') {
    return { turnstileToken: verification.turnstileToken }
  }
  return { capToken: verification.capToken }
}

export function useAuth() {
  const { t } = useI18n()
  function authErrorMessage(error: unknown, fallback: string) {
    const message = getFetchErrorMessage(error, fallback)
    return message === 'Cross-origin request denied' ? t('auth.crossOriginDenied') : message
  }
  const status = useState<AuthStatus>('auth-status', () => 'checking')
  const user = useState<AuthUser | null>('auth-user', () => null)
  const authStatus = useState<AuthStatusResponse | null>('auth-status-response', () => null)
  /** 是否已完成至少一次会话校验（用于避免路由切换时反复全屏 loading） */
  const hasValidatedOnce = useState('auth-validated-once', () => false)

  // A change of identity must discard private state, even when both accounts
  // are authenticated (for example, a login in another browser tab).
  const sessionRevision = useState('auth-session-revision', () => 0)
  const pageResetKey = useState('auth-page-reset-key', () => 0)
  const tagItems = useState<unknown[]>('tags-list', () => [])
  const lastTagIds = useState<number[]>('upload-pref-last-tag-ids', () => [])
  const recentTagIds = useState<number[]>('recent-tag-ids', () => [])
  const cdnMeasurements = useState<Record<string, number | null>>('cdn-measurements', () => ({}))
  const cdnMeasuredAt = useState('cdn-measured-at', () => 0)
  const cdnMeasuring = useState('cdn-measuring', () => false)
  const cdnRoutes = useState<unknown[]>('cdn-routes', () => [])
  const selectedCdn = useState('cdn-selected-origin', () => '')
  const uploadBackend = useState('upload-backend-id', () => '')
  const uploadPolicy = useState<unknown>('go-upload-policy', () => null)
  let disposed = false
  if (getCurrentScope()) {
    onScopeDispose(() => {
      disposed = true
    })
  }

  function setSessionUser(next: AuthUser | null) {
    const previous = user.value
    if (previous?.id !== next?.id || previous?.username !== next?.username || previous?.role !== next?.role) {
      sessionRevision.value++
      tagItems.value = []
      lastTagIds.value = []
      recentTagIds.value = []
      cdnMeasurements.value = {}
      cdnMeasuredAt.value = 0
      cdnMeasuring.value = false
      cdnRoutes.value = []
      selectedCdn.value = ''
      uploadBackend.value = ''
      uploadPolicy.value = null
      if (previous) pageResetKey.value++
    }
    user.value = next
    status.value = next ? 'authenticated' : 'unauthenticated'
  }

  const isChecking = computed(() => status.value === 'checking' && !hasValidatedOnce.value)
  const isAuthenticated = computed(() => status.value === 'authenticated')
  const isAdmin = computed(() => user.value?.role === 'admin')

  async function fetchStatus(): Promise<AuthStatusResponse> {
    const revision = sessionRevision.value
    const data = await $fetch<AuthStatusResponse>('/api/auth/status', {
      credentials: 'include'
    })
    if (revision === sessionRevision.value) {
      authStatus.value = data
      if (user.value) setSessionUser(data.user)
    }
    return data
  }

  async function checkSession(options?: { force?: boolean }) {
    const silent = !options?.force && hasValidatedOnce.value
    if (!silent) {
      status.value = 'checking'
    }
    const revision = sessionRevision.value
    try {
      const data = await fetchStatus()
      if (revision !== sessionRevision.value) return isAuthenticated.value
      hasValidatedOnce.value = true
      setSessionUser(data.user)
      return Boolean(data.user)
    } catch {
      if (revision !== sessionRevision.value) return isAuthenticated.value
      hasValidatedOnce.value = true
      setSessionUser(null)
      return false
    }
  }

  function markUnauthenticated() {
    setSessionUser(null)
    if (authStatus.value) authStatus.value = { ...authStatus.value, user: null }
  }

  async function login(
    credentials: { username: string, password: string, newPassword?: string },
    verification: LoginVerificationPayload
  ): Promise<{ ok: boolean, error?: string, recoveryRequired?: boolean }> {
    try {
      const result = await $fetch<{
        success: boolean
        user?: AuthUser
      }>('/api/auth/login', {
        method: 'POST',
        credentials: 'include',
        body: {
          ...credentials,
          ...buildVerificationBody(verification)
        }
      })
      if (!result.user) return { ok: false, error: t('auth.loginFailed') }
      setSessionUser(result.user)
      hasValidatedOnce.value = true
      await fetchStatus()
      return { ok: true }
    } catch (error: unknown) {
      const data = (error as { data?: { error?: { code?: string } } })?.data
      if (data?.error?.code === 'RECOVERY_PASSWORD_CHANGE_REQUIRED') {
        return { ok: false, recoveryRequired: true }
      }
      return {
        ok: false,
        error: authErrorMessage(error, t('auth.loginFailed'))
      }
    }
  }

  async function register(
    username: string,
    password: string,
    verification: LoginVerificationPayload
  ): Promise<AuthActionResult> {
    const validationError = validateAuthInput(username, password)
    if (validationError) {
      return { ok: false, error: t(`auth.errors.${validationError}`) }
    }

    try {
      const result = await $fetch<{ success: boolean, user: AuthUser }>(
        '/api/auth/register',
        {
          method: 'POST',
          credentials: 'include',
          body: {
            username: username.trim(),
            password,
            ...buildVerificationBody(verification)
          }
        }
      )
      setSessionUser(result.user)
      hasValidatedOnce.value = true
      await fetchStatus()
      return { ok: true }
    } catch (error: unknown) {
      return {
        ok: false,
        error: authErrorMessage(error, t('auth.registerFailed'))
      }
    }
  }

  async function setup(input: {
    username: string
    password: string
    allowRegistration: boolean
    domainSeparation?: boolean
    siteBaseUrl?: string
    imageBaseUrl?: string
  }): Promise<AuthActionResult> {
    const validationError = validateAuthInput(input.username, input.password)
    if (validationError) {
      return { ok: false, error: t(`auth.errors.${validationError}`) }
    }

    try {
      const result = await $fetch<{ success: boolean, user: AuthUser }>(
        '/api/setup',
        {
          method: 'POST',
          credentials: 'include',
          body: {
            username: input.username.trim(),
            password: input.password,
            allowRegistration: input.allowRegistration,
            domainSeparation: input.domainSeparation,
            siteBaseUrl: input.siteBaseUrl,
            imageBaseUrl: input.imageBaseUrl
          }
        }
      )
      setSessionUser(result.user)
      hasValidatedOnce.value = true
      await fetchStatus()
      return { ok: true }
    } catch (error: unknown) {
      return {
        ok: false,
        error: getFetchErrorMessage(error, t('auth.setupFailed'))
      }
    }
  }

  async function changePassword(
    currentPassword: string,
    newPassword: string
  ): Promise<AuthActionResult> {
    if (newPassword.length < AUTH_MIN_PASSWORD_LENGTH) {
      return { ok: false, error: t('password.tooShort') }
    }

    try {
      await $fetch('/api/auth/password', {
        method: 'PATCH',
        credentials: 'include',
        body: { currentPassword, newPassword }
      })
      return { ok: true }
    } catch (error: unknown) {
      return {
        ok: false,
        error: getFetchErrorMessage(error, t('password.changeFailed'))
      }
    }
  }

  async function changeAccount(username: string, currentPassword: string, newPassword: string): Promise<AuthActionResult> {
    if (!AUTH_USERNAME_PATTERN.test(username.trim())) {
      return { ok: false, error: t('auth.errors.invalidUsername') }
    }
    try {
      const result = await $fetch<{ success: boolean, user: AuthUser }>('/api/auth/account', {
        method: 'PATCH',
        credentials: 'include',
        body: { username: username.trim(), currentPassword, newPassword }
      })
      setSessionUser(result.user)
      if (authStatus.value) authStatus.value = { ...authStatus.value, user: result.user }
      return { ok: true }
    } catch (error: unknown) {
      return {
        ok: false,
        error: authErrorMessage(error, t('password.changeFailed'))
      }
    }
  }

  async function logout() {
    try {
      await $fetch('/api/auth/logout', { method: 'POST', credentials: 'include' })
    } catch {
      // Do not report a successful logout if the server did not confirm it.
      await checkSession()
      return
    }
    markUnauthenticated()
    hasValidatedOnce.value = true
    try {
      await fetchStatus()
    } catch {
      // Keep the last public login configuration.
    }
  }

  function handleAuthError(error: unknown) {
    if (disposed) return
    if (isUnauthorizedError(error)) {
      markUnauthenticated()
    } else if (typeof error === 'object' && error !== null && 'statusCode' in error && error.statusCode === 403) {
      void checkSession()
    }
  }

  return {
    status,
    sessionRevision,
    pageResetKey,
    user,
    authStatus,
    isChecking,
    isAuthenticated,
    isAdmin,
    checkSession,
    fetchStatus,
    markUnauthenticated,
    login,
    register,
    setup,
    changePassword,
    changeAccount,
    logout,
    handleAuthError,
    getFetchErrorMessage
  }
}
