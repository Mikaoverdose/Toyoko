import { Search, Server } from 'lucide-react';
import type { Theme } from '../../config/themes';
import NewAppDialog from '../../features/applications/components/NewAppDialog';
import { hostLink } from '../../routes/paths';
import type { HostPage, Route } from '../../routes/paths';
import type { Host } from '../../types/host.types';
import Doodle from '../common/Doodle';
import ThemePicker from '../common/ThemePicker';

const searchable = ['', 'containers', 'images', 'volumes', 'networks'];

export default function Header({
    search,
    onSearch,
    theme,
    onThemeChange,
    hosts,
    current,
    route,
}: {
    search: string;
    onSearch: (search: string) => void;
    theme: Theme;
    onThemeChange: (theme: Theme) => void;
    hosts: Host[];
    current: Host | undefined;
    route: Route;
}) {
    // An app exists only on its own host, so switching leaves its page.
    const page = route.host === null ? '' : (route.page as HostPage);

    return (
        <header className="topbar">
            <a className="brand" href="#/" aria-label="Toyoko home" onClick={() => onSearch('')}>
                <span className="badge-icon">
                    <Doodle motif="cat" className="brand-cat" />
                </span>
                <span>Toyoko</span>
            </a>
            {current && (
                <label className="host-switcher">
                    <Server size={18} aria-hidden="true" />
                    <span className="sr-only">Host</span>
                    <select
                        value={current.id}
                        onChange={(event) => {
                            window.location.hash = hostLink(event.target.value, page);
                        }}
                    >
                        {hosts.map(({ id, name, online }) => (
                            <option key={id} value={id}>
                                {name}
                                {online ? '' : ' (offline)'}
                            </option>
                        ))}
                    </select>
                </label>
            )}
            <form
                className="desk-search"
                role="search"
                onSubmit={(event) => {
                    event.preventDefault();
                    // Pages that can't be searched hand over to Applications.
                    if (
                        current &&
                        (route.host === null ||
                            route.app !== null ||
                            !searchable.includes(route.page))
                    )
                        window.location.hash = hostLink(current.id);
                }}
            >
                <label htmlFor="desk-search" className="sr-only">
                    Search this page
                </label>
                <input
                    id="desk-search"
                    type="search"
                    placeholder="Search apps, containers, images…"
                    value={search}
                    onChange={(event) => onSearch(event.target.value)}
                />
                <button type="submit" aria-label="Search">
                    <Search size={19} aria-hidden="true" />
                </button>
            </form>
            <div className="topbar-controls">
                <ThemePicker theme={theme} onChange={onThemeChange} />
                {current && <NewAppDialog key={current.id} />}
            </div>
        </header>
    );
}
