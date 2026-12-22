export type Health = 'healthy' | 'progressing' | 'degraded' | 'unknown'
export type Status = Health | 'synced' | 'outofsync'

export type Container = {
  id: string
  name: string
  health: Health
  // Docker's human-readable status, e.g. "Up 2 hours".
  status: string
}

export type ContainerDetail = {
  id: string
  name: string
  app: string
  service: string
  image: string
  health: Health
  state: string
  exitCode: number
  restartCount: number
  startedAt: string
  finishedAt: string
  networks: string[]
}

// One row of the Containers page; app and service are empty for standalone
// containers.
export type ContainerSummary = {
  id: string
  name: string
  app: string
  service: string
  image: string
  health: Health
  state: string
  // Docker's human-readable status, e.g. "Exited (1) 5 minutes ago".
  status: string
  // Formatted like `docker ps`, e.g. "0.0.0.0:8080->80/tcp".
  ports: string[]
  created: string
}

export type LogLine = {
  stream: 'stdout' | 'stderr'
  // RFC 3339, empty when Docker sent none.
  time: string
  text: string
}

// Time is in ms, cpu in percent of one core, memory in bytes, network in
// bytes per second.
export type StatsSample = {
  time: number
  cpu: number
  memory: number
  memoryLimit: number
  networkRx: number
  networkTx: number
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
