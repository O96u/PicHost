export interface SiteBranding {
  siteName: string
  siteDescription: string
  defaultLocale: 'browser' | 'zh-CN' | 'en'
  defaultTheme: 'system' | 'light' | 'dark'
  siteTimeZone: string
  logoUrl: string
  faviconUrl: string
}

export function useSiteBranding() {
  const branding = useState<SiteBranding>('site-branding', () => ({
    siteName: 'PicHost',
    siteDescription: '',
    defaultLocale: 'browser',
    defaultTheme: 'system',
    siteTimeZone: 'UTC',
    logoUrl: '',
    faviconUrl: ''
  }))

  async function refreshBranding() {
    const value = await $fetch<SiteBranding>('/api/site/branding')
    branding.value = value
    return value
  }

  return { branding, refreshBranding }
}

export function hasAppearanceOverride(key: 'locale' | 'theme') {
  try {
    return localStorage.getItem('pichost-appearance-' + key) === 'manual'
  } catch {
    return false
  }
}

export function markAppearanceOverride(key: 'locale' | 'theme') {
  try {
    localStorage.setItem('pichost-appearance-' + key, 'manual')
  } catch {
    // Personal preferences remain usable even with restricted browser storage.
  }
}
