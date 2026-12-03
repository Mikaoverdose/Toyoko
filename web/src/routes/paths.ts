export function appLink(id: string) {
  return `#/apps/${encodeURIComponent(id)}`
}

export function appIdFromRoute(route: string) {
  if (!route.startsWith('#/apps/')) return null
  try {
    return decodeURIComponent(route.slice('#/apps/'.length)) || null
  } catch {
    return null
  }
}
