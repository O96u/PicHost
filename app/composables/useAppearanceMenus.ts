import type { DropdownMenuItem } from '@nuxt/ui'

export function useAppearanceMenus() {
  const colorMode = useColorMode()
  const { branding } = useSiteBranding()
  const { locale, locales, setLocale, t } = useI18n()

  const themeIcon = computed(() => {
    if (colorMode.preference === 'system') return 'i-lucide-monitor'
    return colorMode.preference === 'dark' ? 'i-lucide-moon' : 'i-lucide-sun'
  })

  const localeMenuItems = computed<DropdownMenuItem[][]>(() => [[
    { label: locale.value === 'zh-CN' ? '使用站点默认语言' : 'Use site default', icon: 'i-lucide-rotate-ccw', onSelect: () => { void resetLocale() } },
    ...locales.value.map(loc => ({
      label: t(`locale.${loc.code}`),
      icon: 'i-lucide-languages',
      type: 'checkbox' as const,
      checked: locale.value === loc.code,
      onUpdateChecked(checked: boolean) {
        if (checked && typeof loc.code === 'string') {
          void setLocalePreference(loc.code)
        }
      }
    }))
  ]])

  const themeMenuItems = computed<DropdownMenuItem[][]>(() => [[
    { label: locale.value === 'zh-CN' ? '使用站点默认主题' : 'Use site default', icon: 'i-lucide-rotate-ccw', onSelect: resetTheme },
    {
      label: t('theme.light'),
      icon: 'i-lucide-sun',
      type: 'checkbox',
      checked: colorMode.preference === 'light',
      onUpdateChecked(checked: boolean) {
        if (checked) setThemePreference('light')
      }
    },
    {
      label: t('theme.dark'),
      icon: 'i-lucide-moon',
      type: 'checkbox',
      checked: colorMode.preference === 'dark',
      onUpdateChecked(checked: boolean) {
        if (checked) setThemePreference('dark')
      }
    },
    {
      label: t('theme.system'),
      icon: 'i-lucide-monitor',
      type: 'checkbox',
      checked: colorMode.preference === 'system',
      onUpdateChecked(checked: boolean) {
        if (checked) setThemePreference('system')
      }
    }
  ]])

  const themeOptions = computed(() => [
    {
      value: 'light' as const,
      label: t('theme.light'),
      icon: 'i-lucide-sun'
    },
    {
      value: 'dark' as const,
      label: t('theme.dark'),
      icon: 'i-lucide-moon'
    },
    {
      value: 'system' as const,
      label: t('theme.system'),
      icon: 'i-lucide-monitor'
    }
  ])

  const localeOptions = computed(() =>
    locales.value.map(loc => ({
      code: String(loc.code),
      label: t(`locale.${loc.code}`)
    }))
  )

  function setThemePreference(value: 'light' | 'dark' | 'system') {
    markAppearanceOverride('theme')
    colorMode.preference = value
  }

  async function setLocalePreference(code: string) {
    if (code === 'zh-CN' || code === 'en') {
      markAppearanceOverride('locale')
      await setLocale(code)
    }
  }

  function resetTheme() {
    try {
      localStorage.setItem('pichost-appearance-theme', 'default')
    } catch {
      // Browser storage may be unavailable.
    }
    colorMode.preference = branding.value.defaultTheme
  }

  async function resetLocale() {
    try {
      localStorage.removeItem('pichost-appearance-locale')
    } catch {
      // Browser storage may be unavailable.
    }
    await setLocale(branding.value.defaultLocale === 'browser' ? (navigator.language.toLowerCase().startsWith('zh') ? 'zh-CN' : 'en') : branding.value.defaultLocale)
  }

  return {
    themeIcon,
    localeMenuItems,
    themeMenuItems,
    localeOptions,
    themeOptions,
    setThemePreference,
    setLocalePreference
  }
}
