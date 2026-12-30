export type Health = 'completed' | 'healthy' | 'progressing' | 'degraded' | 'unknown';
export type Status = Health | 'synced' | 'outofsync';

export type Container = {
    id: string;
    name: string;
    health: Health;
    // Docker's human-readable status, e.g. "Up 2 hours".
    status: string;
};

export type ContainerDetail = {
    id: string;
    name: string;
    app: string;
    service: string;
    image: string;
    health: Health;
    state: string;
    exitCode: number;
    restartCount: number;
    startedAt: string;
    finishedAt: string;
    networks: string[];
};

// How a container was set up. It is apart from ContainerDetail because env
// often holds secrets.
export type ContainerConfig = {
    command: string[];
    // As in a compose file, e.g. "no" or "on-failure:3".
    restart: string;
    // In bytes, and in cores; 0 means no limit.
    memory: number;
    cpus: number;
    // Formatted like `docker ps`.
    ports: string[];
    mounts: { type: string; source: string; target: string; readOnly: boolean }[];
    env: { name: string; value: string }[];
};

// One row of the Containers page; app and service are empty for standalone
// containers.
export type ContainerSummary = {
    id: string;
    name: string;
    app: string;
    service: string;
    image: string;
    health: Health;
    state: string;
    // Docker's human-readable status, e.g. "Exited (1) 5 minutes ago".
    status: string;
    // Formatted like `docker ps`, e.g. "0.0.0.0:8080->80/tcp".
    ports: string[];
    created: string;
};

export type LogLine = {
    stream: 'stdout' | 'stderr';
    // RFC 3339, empty when Docker sent none.
    time: string;
    text: string;
};

// Time is in ms, cpu in percent of one core, memory in bytes, network in
// bytes per second.
export type StatsSample = {
    time: number;
    cpu: number;
    memory: number;
    memoryLimit: number;
    networkRx: number;
    networkTx: number;
};

export type Service = {
    name: string;
    image: string;
    containers: Container[];
    // Pulling and deploying again gives it a newer image.
    update: boolean;
};

type Change = {
    service: string;
    detail: string;
    kind: 'changed' | 'new';
};

type SyncPlan = {
    message: string;
    changes: Change[];
    file: string;
    diff: string[];
    order: string[];
};

export type Application = {
    id: string;
    name: string;
    path: string;
    branch: string;
    health: Health;
    revision: string;
    target: string;
    lastSync: string;
    method: 'auto' | 'manual';
    services: Service[];
    plan?: SyncPlan;
    // Managed apps can be edited and deployed; adopted ones were started
    // outside Toyoko and keep their own folder.
    managed: boolean;
    adopted: boolean;
    // Any of its services has an update.
    update: boolean;
    // The operation running right now.
    operation: Operation | null;
};

export type AppAction = 'up' | 'restart' | 'pull' | 'update';

// One compose command Toyoko ran on an app.
export type Operation = {
    id: number;
    app: string;
    // Older versions could take apps down and delete them; the history still says so.
    action: AppAction | 'down' | 'delete';
    status: 'running' | 'succeeded' | 'failed';
    startedAt: string;
    // Empty while it runs.
    finishedAt: string;
};

export type OperationMessage = {
    operation: Operation;
    // What was written since the previous message.
    output: string;
};

export type ComposeFiles = {
    compose: string;
    env: string;
    // Sent back when saving, so changes made on disk are noticed.
    version: string;
};
