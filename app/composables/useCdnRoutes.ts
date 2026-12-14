import type { CdnRoute } from '~/types/cdn'
import type { ImageItem } from '~/types/image'

export function useCdnRoutes() {
  const { sessionRevision } = useAuth()
  const { locale } = useI18n()
  const routes = useState<CdnRoute[]>('cdn-routes', () => [])
  const selectedCdn = useState<string>('cdn-selected-origin', () => '')
  const measurements = useState<Record<string, number | null>>('cdn-measurements', () => ({}))
  const measuring = useState('cdn-measuring', () => false)
  const measuredAt = useState('cdn-measured-at', () => 0)
  const options = computed(() => [
    { label: locale.value === 'zh-CN' ? '默认线路' : 'Default route', value: '' },
    ...routes.value.map(route => ({ label: route.name + (typeof measurements.value[route.origin] === 'number' ? ' · ' + measurements.value[route.origin] + ' ms' : measurements.value[route.origin] === null ? ' · ' + (locale.value === 'zh-CN' ? '不可达' : 'Unavailable') : ''), value: route.origin }))
  ])
  async function loadCdnRoutes() {
    const revision = sessionRevision.value
    try {
      const data = await $fetch<{ routes: CdnRoute[] }>('/api/image-cdn-routes', { credentials: 'include' })
      if (revision !== sessionRevision.value) return
      routes.value = data.routes
      if (!routes.value.some(route => route.origin === selectedCdn.value)) selectedCdn.value = ''
    } catch {
      if (revision !== sessionRevision.value) return
      routes.value = []
      selectedCdn.value = ''
    }
  }
  async function measureRoutes(force = false) {
    if (measuring.value || !routes.value.length || (!force && Date.now() - measuredAt.value < 300000)) return
    const revision = sessionRevision.value
    const snapshot = [...routes.value]
    measuring.value = true
    try {
      const results: Record<string, number | null> = {}
      for (let i = 0; i < snapshot.length; i += 4) {
        if (revision !== sessionRevision.value) return
        await Promise.all(snapshot.slice(i, i + 4).map(async (route) => {
          const nonce = Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')
          const start = performance.now()
          try {
            const res = await fetch(route.origin + '/_pichost/cdn-probe?nonce=' + nonce, { credentials: 'omit', cache: 'no-store', redirect: 'error', signal: AbortSignal.timeout(8000) })
            const data = await res.json()
            results[route.origin] = res.ok && data.nonce === nonce && data.service === 'pichost-cdn' ? Math.round(performance.now() - start) : null
          } catch {
            results[route.origin] = null
          }
        }))
      }
      if (revision === sessionRevision.value) {
        measurements.value = results
        measuredAt.value = Date.now()
      }
    } finally {
      if (revision === sessionRevision.value) measuring.value = false
    }
  }
  async function selectFastest() {
    if (measuring.value) return
    const revision = sessionRevision.value
    await measureRoutes(true)
    if (revision !== sessionRevision.value) return
    const candidates = routes.value.filter(route => typeof measurements.value[route.origin] === 'number')
    candidates.sort((a, b) => Number(measurements.value[a.origin]) - Number(measurements.value[b.origin]))
    selectedCdn.value = candidates[0]?.origin ?? ''
  }
  function routeImage(item: ImageItem, origin = selectedCdn.value): ImageItem {
    if (!origin || !routes.value.some(route => route.origin === origin)) return item
    const url = origin + '/' + item.key
    return { ...item, url, markdown: item.markdown.replace(item.url, url), html: item.html.replace(item.url, url) }
  }
  return { routes, selectedCdn, options, loadCdnRoutes, routeImage, measureRoutes, selectFastest, measuring }
}
