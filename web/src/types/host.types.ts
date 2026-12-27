// A machine with a Toyoko agent.
export type Host = {
    id: string;
    name: string;
    online: boolean;
    // RFC 3339, empty when its agent never connected.
    lastSeen: string;
};

// The answer to adding a host. The token is never shown again.
export type NewHostToken = {
    id: string;
    token: string;
    image: string;
};

export type HostInfo = {
    name: string;
    os: string;
    kernel: string;
    arch: string;
    dockerVersion: string;
    cpus: number;
    // Total, in bytes.
    memory: number;
};

export type DiskUse = { count: number; size: number; reclaimable: number };

export type Disk = Record<'images' | 'containers' | 'volumes' | 'buildCache', DiskUse>;

export type DockerEvent = {
    type: 'container' | 'image' | 'volume' | 'network';
    id: string;
    name: string;
    app: string;
    action: string;
    // Unix seconds.
    time: number;
};

export type Image = {
    id: string;
    tags: string[];
    size: number;
    // Unix seconds.
    created: number;
    // Names of the containers made from it, running or not.
    usedBy: string[];
    // The registry has a newer version of one of its tags.
    update: boolean;
};

export type Volume = {
    name: string;
    driver: string;
    app: string;
    anonymous: boolean;
    created: string;
    usedBy: string[];
};

export type Network = {
    id: string;
    name: string;
    driver: string;
    app: string;
    internal: boolean;
    subnets: string[];
    builtin: boolean;
    containers: string[];
};

export type Pruned = {
    deleted: number;
    // What Docker refused to delete.
    kept: string[];
    // Bytes, or -1 when Docker could not tell.
    reclaimed: number;
};

export type PullProgress = {
    layer: string;
    status: string;
    current: number;
    total: number;
};
