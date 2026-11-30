import type { Application } from '../types/app.types'

export function containerCounts(app: Application) {
  const containers = app.services.flatMap((item) => item.containers)
  return { up: containers.filter((item) => item.health === 'healthy').length, total: containers.length }
}

export function plural(count: number, name: string) {
  return `${count} ${name}${count === 1 ? '' : 's'}`
}
