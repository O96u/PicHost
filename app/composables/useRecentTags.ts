const MAX_RECENT = 12

// Recent tags belong to the authenticated session. Do not read the legacy
// device-wide localStorage key, which may contain another account's IDs.
export function useRecentTags() {
  const recentIds = useState<number[]>('recent-tag-ids', () => [])

  function recordRecent(tagIds: number[]) {
    if (!tagIds.length) return
    recentIds.value = [
      ...tagIds,
      ...recentIds.value.filter(id => !tagIds.includes(id))
    ].slice(0, MAX_RECENT)
  }

  return {
    recentIds,
    recordRecent
  }
}
