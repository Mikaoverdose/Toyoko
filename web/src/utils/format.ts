import type { Application } from '../types/app.types'

export function containerCounts(app: Application) {
  const containers = app.services.flatMap((item) => item.containers)
  return { up: containers.filter((item) => item.health === 'healthy').length, total: containers.length }
}

// Git source of an app, or "unknown" until a Git source is configured.
export function source(app: Application) {
  return app.path ? `${app.path} · ${app.branch}` : 'unknown'
}

export function plural(count: number, name: string) {
  return `${count} ${name}${count === 1 ? '' : 's'}`
}

// Docker reports an image whose tag was removed by its full ID; shorten it
// to the 12 hex characters `docker ps` shows.
export function shortImage(image: string) {
  return image.startsWith('sha256:') ? image.slice(7, 19) : image
}

export function formatBytes(bytes: number) {
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
  let unit = 0
  while (bytes >= 1024 && unit < units.length - 1) {
    bytes /= 1024
    unit++
  }
  return `${bytes.toFixed(unit > 0 && bytes < 100 ? 1 : 0)} ${units[unit]}`
}
