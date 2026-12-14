import type { CdnRoute } from '~/types/cdn'
import type { ImageItem } from '~/types/image'

export function useCdnRoutes() {
  const { sessionRevision } = useAuth()
  const { locale } = useI18n()
  const routes = useState<CdnRoute[]>('cdn-routes', () => [])
  const selectedCdn = useState<string>('cdn-selected-origin', () => '')
  const options = computed(() => [
    { label: locale.value === 'zh-CN' ? '默认线路' : 'Default route', value: '' },
    ...routes.value.map(route => ({ label: route.name, value: route.origin }))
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
  function routeImage(item: ImageItem, origin = selectedCdn.value): ImageItem {
    if (!origin || !routes.value.some(route => route.origin === origin)) return item
    const url = origin + '/' + item.key
    return { ...item, url, markdown: item.markdown.replace(item.url, url), html: item.html.replace(item.url, url) }
  }
  return { routes, selectedCdn, options, loadCdnRoutes, routeImage }
}
