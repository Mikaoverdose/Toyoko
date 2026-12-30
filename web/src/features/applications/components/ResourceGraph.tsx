import { Background, Controls, Handle, Position, ReactFlow } from '@xyflow/react';
import type { Edge, FitViewOptions, Node, NodeProps, NodeTypes } from '@xyflow/react';
import { useQuery } from '@tanstack/react-query';
import {
    Check,
    CircleAlert,
    CircleCheck,
    HardDrive,
    LayoutGrid,
    LoaderCircle,
    Network as NetworkIcon,
    Package,
} from 'lucide-react';
import { memo, useMemo } from 'react';
import type { CSSProperties } from 'react';
import { containerQueries, networksQuery, volumesQuery } from '../../../api/queries';
import Doodle from '../../../components/common/Doodle';
import { useHost } from '../../../hooks/useHost';
import { plural, shortImage } from '../../../utils/format';
import { imageName, serviceRole } from '../serviceRoles';
import type { ServiceRole } from '../serviceRoles';
import type { Application, Container, ContainerSummary } from '../../../types/app.types';
import type { Network, Volume } from '../../../types/host.types';

type GraphNode = Node<
    {
        kind: 'application' | 'network' | 'service' | 'container' | 'volume';
        title: string;
        subtitle: string;
        // The full subtitle, when the shown one is shortened.
        hint?: string;
        role?: ServiceRole;
        // Open to the outside, e.g. ":80 :443".
        ports?: string;
        selected?: boolean;
        status?: Container['health'];
        onSelect?: (name: string) => void;
    },
    'sticker'
>;

// The bottom leaves room for the zoom buttons.
const fitOptions = {
    padding: { x: '4%', top: '5%', bottom: '72px' },
    maxZoom: 1.05,
} satisfies FitViewOptions;
const gap = 80;
const nodeHeight = 64;
const kindNames = {
    application: 'app',
    network: 'network',
    service: 'service',
    container: 'container',
    volume: 'volume',
};
const kindIcons = { application: LayoutGrid, network: NetworkIcon, volume: HardDrive };
// The columns are too close for the default offset, which bends the lines.
const edgeOptions = { type: 'smoothstep', pathOptions: { offset: 10 } };
const nodeStates = {
    completed: { icon: Check, className: 'text-muted' },
    healthy: { icon: CircleCheck, className: 'text-healthy' },
    progressing: { icon: LoaderCircle, className: 'text-progressing' },
    degraded: { icon: CircleAlert, className: 'text-degraded' },
    unknown: null,
};

const StickerNode = memo(function StickerNode({ data }: NodeProps<GraphNode>) {
    const { kind, title, subtitle, hint, role, ports, selected, status, onSelect } = data;
    const Icon =
        role?.icon ?? (kind === 'service' || kind === 'container' ? Package : kindIcons[kind]);
    const roleClass = role ? `role-${role.id}` : '';
    const state = status && nodeStates[status];
    const contents = (
        <>
            <span
                className={`small-icon ${status === 'degraded' ? 'status-degraded' : roleClass}`}
                title={role?.label || undefined}
            >
                <Icon size={16} aria-hidden="true" />
            </span>
            <span className="graph-node-label">
                <span className="graph-node-kind">
                    {kindNames[kind]}
                    {ports && ` ${ports}`}
                </span>
                <strong>{title}</strong>
                <small title={hint}>{subtitle}</small>
            </span>
            {state && (
                <state.icon
                    className={`graph-node-status ${state.className}`}
                    size={15}
                    aria-hidden="true"
                />
            )}
        </>
    );

    return (
        <>
            <Handle type="target" position={Position.Left} />
            {kind === 'container' ? (
                <button
                    className="graph-node nodrag nopan"
                    type="button"
                    aria-pressed={selected}
                    onClick={() => onSelect?.(title)}
                >
                    {contents}
                </button>
            ) : (
                <div className={`graph-node graph-node-${kind}`}>{contents}</div>
            )}
            <Handle type="source" position={Position.Right} />
        </>
    );
});

const nodeTypes = { sticker: StickerNode } satisfies NodeTypes;

// The host's side of ports like "0.0.0.0:8080->80/tcp". Docker lists each one
// again for IPv6.
function openPorts(ports: string[] = []) {
    const published = ports
        .filter((port) => port.includes('->'))
        .map((port) => port.split('->')[0].split(':').at(-1));
    return [...new Set(published)].map((port) => `:${port}`).join(' ');
}

function buildGraph(
    app: Application,
    volumes: Volume[],
    networks: Network[],
    containers: ContainerSummary[],
    network: boolean,
    selected: string | null,
    onSelect: (name: string) => void,
) {
    const nodes: GraphNode[] = [];
    const edges: Edge[] = [];
    const names = new Set(app.services.flatMap((item) => item.containers.map(({ name }) => name)));
    // Also networks of other apps, when a container joined them.
    const joined = networks.filter(
        (item) => item.app === app.id || item.containers.some((name) => names.has(name)),
    );
    const placed = new Set<string>();
    let row = 0;

    function addNode(id: string, x: number, y: number, width: number, data: GraphNode['data']) {
        nodes.push({ id, type: 'sticker', position: { x, y }, width, height: nodeHeight, data });
    }

    function addVolume(volume: Volume, x: number, y: number, width: number) {
        placed.add(volume.name);
        const users = volume.usedBy.length;
        addNode(`volume-${volume.name}`, x, y, width, {
            kind: 'volume',
            // Compose puts the app's name in front, and Docker's own names are random.
            title: volume.anonymous
                ? volume.name.slice(0, 12)
                : volume.name.replace(`${app.name}_`, ''),
            subtitle: volume.anonymous
                ? 'no name'
                : users
                  ? plural(users, 'container')
                  : 'not used',
            hint: volume.name,
        });
    }

    function addNetwork(item: Network, x: number, y: number, width: number) {
        const users = item.containers.filter((name) => names.has(name)).length;
        addNode(`network-${item.name}`, x, y, width, {
            kind: 'network',
            title: item.name.replace(`${app.name}_`, ''),
            subtitle: users ? plural(users, 'container') : 'not used',
            hint: item.name,
        });
    }

    // Something that containers share gets curves: straight lines would run
    // over each other and seem to connect everything.
    function connectShared(source: string, target: string) {
        edges.push({ id: `${source}:${target}`, source, target, type: 'default' });
    }

    function connect(source: string, target: string, degraded = false) {
        edges.push({
            id: `${source}:${target}`,
            source,
            target,
            className: degraded ? 'edge-degraded' : undefined,
        });
    }

    for (const service of app.services) {
        const serviceId = `service-${service.name}`;
        const role = serviceRole(service);
        const first = row;
        const index = nodes.length;
        for (const container of service.containers) {
            const status = container.status.toLowerCase();
            // A shared volume sits next to the first container that uses it.
            const own = network
                ? []
                : volumes.filter(
                      ({ name, usedBy }) => !placed.has(name) && usedBy.includes(container.name),
                  );
            const rows = Math.max(1, own.length);
            const y = (row + (rows - 1) / 2) * gap;
            addNode(container.name, network ? 290 : 388, y, network ? 208 : 200, {
                kind: 'container',
                title: container.name,
                // The check mark already says healthy.
                subtitle: status.replace(' (healthy)', ''),
                hint: status,
                role,
                ports: openPorts(containers.find(({ id }) => id === container.id)?.ports),
                status: container.health,
                selected: container.name === selected,
                onSelect,
            });
            if (!network) connect(serviceId, container.name, container.health === 'degraded');
            own.forEach((volume, i) => addVolume(volume, 636, (row + i) * gap, 170));
            row += rows;
        }
        if (network) continue;
        if (!service.containers.length) row += 1;
        addNode(serviceId, 172, ((first + row - 1) / 2) * gap, 184, {
            kind: 'service',
            title: service.name,
            subtitle: imageName(shortImage(service.image)),
            hint: service.image,
            role,
        });
        // Screen readers read the service before its containers.
        nodes.splice(index, 0, ...nodes.splice(-1));
        connect('root', serviceId);
    }

    if (network) {
        const start = Math.max(0, (row - joined.length) / 2);
        joined.forEach((item, i) => {
            addNetwork(item, 0, (start + i) * gap, 192);
            for (const name of item.containers.filter((user) => names.has(user))) {
                connectShared(`network-${item.name}`, name);
            }
        });
        return { nodes, edges, height: Math.max(row, joined.length) * gap };
    }

    for (const item of joined) {
        addNetwork(item, 172, row * gap, 184);
        connect('root', `network-${item.name}`);
        row += 1;
    }
    for (const volume of volumes) {
        if (placed.has(volume.name)) {
            for (const user of volume.usedBy.filter((name) => names.has(name))) {
                connectShared(user, `volume-${volume.name}`);
            }
        } else if (volume.app === app.id) {
            addVolume(volume, 172, row * gap, 184);
            connect('root', `volume-${volume.name}`);
            row += 1;
        }
    }

    nodes.unshift({
        id: 'root',
        type: 'sticker',
        position: { x: 0, y: (Math.max(0, row - 1) * gap) / 2 },
        width: 140,
        height: nodeHeight,
        data: {
            kind: 'application',
            title: app.name,
            subtitle: plural(app.services.length, 'service'),
        },
    });

    return { nodes, edges, height: row * gap };
}

export default function ResourceGraph({
    app,
    network,
    selected,
    onSelect,
}: {
    app: Application;
    network: boolean;
    selected: string | null;
    onSelect: (name: string) => void;
}) {
    const host = useHost();
    const volumes = useQuery(volumesQuery(host));
    const networks = useQuery(networksQuery(host));
    const containers = useQuery(containerQueries.list(host));
    const { nodes, edges, height } = useMemo(
        () =>
            buildGraph(
                app,
                volumes.data ?? [],
                networks.data ?? [],
                containers.data ?? [],
                network,
                selected,
                onSelect,
            ),
        [app, volumes.data, networks.data, containers.data, network, selected, onSelect],
    );

    // The map is fitted to its frame once, so wait for everything on it.
    if (volumes.isPending || networks.isPending || containers.isPending) {
        return (
            <p className="sticker empty-state" role="status">
                Loading the resource map…
            </p>
        );
    }

    const missing = [
        !volumes.data && 'volumes',
        !networks.data && 'networks',
        !containers.data && 'ports',
    ].filter(Boolean);

    return (
        <section
            className="sticker graph-frame"
            aria-label={network ? 'Container network' : 'Resource map'}
        >
            {missing.length > 0 && (
                <p className="graph-missing" role="alert">
                    Could not load the {missing.join(' and ')}, so they are missing here.
                </p>
            )}
            <div
                className="graph-canvas"
                style={{ '--graph-height': `${height}px` } as CSSProperties}
            >
                <ReactFlow
                    nodes={nodes}
                    edges={edges}
                    nodeTypes={nodeTypes}
                    defaultEdgeOptions={edgeOptions}
                    fitView
                    fitViewOptions={fitOptions}
                    attributionPosition="top-right"
                    nodesDraggable={false}
                    nodesConnectable={false}
                    nodesFocusable={false}
                    edgesFocusable={false}
                    elementsSelectable={false}
                    zoomOnScroll={false}
                    minZoom={0.3}
                >
                    <Background
                        gap={18}
                        size={2}
                        color="color-mix(in srgb, var(--color-deep) 40%, transparent)"
                    />
                    <Controls
                        fitViewOptions={fitOptions}
                        showInteractive={false}
                        position="bottom-right"
                        orientation="horizontal"
                    />
                </ReactFlow>
                <Doodle motif="sparkle" className="graph-sparkle" />
                <Doodle motif="slime" className="graph-slime" />
            </div>
        </section>
    );
}
