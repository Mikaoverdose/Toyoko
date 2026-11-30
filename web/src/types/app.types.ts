export type Health = 'healthy' | 'progressing' | 'degraded' | 'unknown'
export type Status = Health | 'synced' | 'outofsync'

export type Container = {
  name: string
  health: Health
}

export type Service = {
  name: string
  image: string
  containers: Container[]
}

type Change = {
  service: string
  detail: string
  kind: 'changed' | 'new'
}

type SyncPlan = {
  message: string
  changes: Change[]
  file: string
  diff: string[]
  order: string[]
}

export type Application = {
  id: string
  name: string
  path: string
  branch: string
  health: Health
  revision: string
  target: string
  lastSync: string
  method: 'auto' | 'manual'
  services: Service[]
  plan?: SyncPlan
}

export type SyncEntry = Pick<Application, 'id' | 'name' | 'revision' | 'method'> & {
  when: string
  status: 'progressing' | 'healthy'
}
