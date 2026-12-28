import { Background, Controls, Handle, Position, ReactFlow } from '@xyflow/react';
import type { Edge, FitViewOptions, Node, NodeProps, NodeTypes } from '@xyflow/react';
import { useQuery } from '@tanstack/react-query';
import {
    CircleAlert,
    CircleCheck,
    HardDrive,
    LayoutGrid,
    LoaderCircle,
    Network,
    Package,
} from 'lucide-react';
import { memo, useMemo } from 'react';
import type { CSSProperties } from 'react';
import { volumesQuery } from '../../../api/queries';
import Doodle from '../../../components/common/Doodle';
import { useHost } from '../../../hooks/useHost';
import { plural, shortImage } from '../../../utils/format';
import { imageName, serviceRole } from '../serviceRoles';
import type { ServiceRole } from '../serviceRoles';
import type { Application, Container } from '../../../types/app.types';
import type { Volume } from '../../../types/host.types';

type GraphNode = Node<
    {
        kind: 'application' | 'network' | 'service' | 'container' | 'volume';
        title: string;
        subtitle: string;
        // The full subtitle, when the shown one is shortened.
        hint?: string;
        role?: ServiceRole;
        selected?: boolean;
        status?: Container['health'];
        onSelect?: (name: string) => void;
    },
    'sticker'
>;

const fitOptions = { padding: '5%', maxZoom: 1.05 } satisfies FitViewOptions;
const gap = 80;
const nodeHeight = 64;
const kindNames = {
    application: 'app',
    network: 'network',
    service: 'service',
    container: 'container',
    volume: 'volume',
};
const kindIcons = { application: LayoutGrid, network: Network, volume: HardDrive };
const edgeOptions = { type: 'smoothstep' };
const nodeStates = {
    healthy: { icon: CircleCheck, className: 'text-healthy' },
    progressing: { icon: LoaderCircle, className: 'text-progressing' },
    degraded: { icon: CircleAlert, className: 'text-degraded' },
    unknown: null,
};

const StickerNode = memo(function StickerNode({ data }: NodeProps<GraphNode>) {
    const { kind, title, subtitle, hint, role, selected, status, onSelect } = data;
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
                <span className="graph-node-kind">{kindNames[kind]}</span>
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

function buildGraph(
    app: Application,
    volumes: Volume[],
    network: boolean,
    selected: string | null,
    onSelect: (name: string) => void,
) {
    const nodes: GraphNode[] = [];
    const edges: Edge[] = [];
    const names = new Set(app.services.flatMap((item) => item.containers.map(({ name }) => name)));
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
                  ? `used by ${plural(users, 'container')}`
                  : 'not used',
            hint: volume.name,
        });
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
            addNode(container.name, network ? 265 : 388, y, network ? 208 : 200, {
                kind: 'container',
                title: container.name,
                // The check mark already says healthy.
                subtitle: status.replace(' (healthy)', ''),
                hint: status,
                role,
                status: container.health,
                selected: container.name === selected,
                onSelect,
            });
            connect(network ? 'root' : serviceId, container.name, container.health === 'degraded');
            own.forEach((volume, i) => addVolume(volume, 620, (row + i) * gap, 170));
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

    if (!network) {
        for (const volume of volumes) {
            if (placed.has(volume.name)) {
                for (const user of volume.usedBy.filter((name) => names.has(name))) {
                    connect(user, `volume-${volume.name}`);
                }
            } else if (volume.app === app.id) {
                addVolume(volume, 172, row * gap, 184);
                connect('root', `volume-${volume.name}`);
                row += 1;
            }
        }
    }

    nodes.unshift({
        id: 'root',
        type: 'sticker',
        position: { x: 0, y: (Math.max(0, row - 1) * gap) / 2 },
        width: network ? 192 : 140,
        height: nodeHeight,
        data: network
            ? {
                  kind: 'network',
                  title: `${app.name}_default`,
                  subtitle: plural(names.size, 'container'),
              }
            : {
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
    const volumes = useQuery(volumesQuery(useHost()));
    const { nodes, edges, height } = useMemo(
        () => buildGraph(app, volumes.data ?? [], network, selected, onSelect),
        [app, volumes.data, network, selected, onSelect],
    );

    // The map is fitted to its frame once, so wait for everything on it.
    if (volumes.isPending) {
        return (
            <p className="sticker empty-state" role="status">
                Loading the resource map…
            </p>
        );
    }

    return (
        <section
            className="sticker graph-frame"
            aria-label={network ? 'Container network' : 'Resource map'}
        >
            {volumes.isError && (
                <p className="graph-missing" role="alert">
                    Could not load the volumes, so they are missing here.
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
