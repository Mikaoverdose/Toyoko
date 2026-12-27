import {
    Boxes,
    Gauge,
    GitBranch,
    HardDrive,
    Layers,
    LayoutGrid,
    Network,
    Server,
    SlidersHorizontal,
} from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { useHost } from '../../hooks/useHost';
import { hostLink } from '../../routes/paths';
import type { HostPage, Route } from '../../routes/paths';
import Doodle from '../common/Doodle';

const hostNavigation: { label: string; page: HostPage; icon: LucideIcon }[] = [
    { label: 'Dashboard', page: 'dashboard', icon: Gauge },
    { label: 'Applications', page: '', icon: LayoutGrid },
    { label: 'Containers', page: 'containers', icon: Boxes },
    { label: 'Images', page: 'images', icon: Layers },
    { label: 'Volumes', page: 'volumes', icon: HardDrive },
    { label: 'Networks', page: 'networks', icon: Network },
    { label: 'Repositories', page: 'repositories', icon: GitBranch },
];

const navigation = [
    { label: 'Hosts', page: 'hosts', icon: Server },
    { label: 'Settings', page: 'settings', icon: SlidersHorizontal },
];

export default function Sidebar({ route, onNavigate }: { route: Route; onNavigate: () => void }) {
    const host = useHost();

    const link = (label: string, href: string, current: boolean, Icon: LucideIcon) => (
        <a href={href} key={label} aria-current={current ? 'page' : undefined} onClick={onNavigate}>
            <Icon size={18} aria-hidden="true" />
            {label}
        </a>
    );

    return (
        <nav className="sticker sidebar" aria-label="Main navigation">
            {host &&
                hostNavigation.map(({ label, page, icon }) =>
                    link(
                        label,
                        hostLink(host, page),
                        route.host !== null && route.page === page,
                        icon,
                    ),
                )}
            {navigation.map(({ label, page, icon }) =>
                link(label, `#/${page}`, route.host === null && route.page === page, icon),
            )}
            <Doodle motif="mug" className="sidebar-mug" />
            <Doodle motif="plant" className="sidebar-plant" />
            <Doodle motif="sparkle" className="sidebar-sparkle" />
        </nav>
    );
}
