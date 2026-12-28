import {
    Bot,
    Clock,
    Cog,
    Database,
    Globe,
    ListChecks,
    Package,
    Server,
    Waypoints,
    Zap,
} from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import type { Service } from '../../types/app.types';

export type ServiceRole = {
    id: string;
    // Empty when Toyoko can't tell what the service does.
    label: string;
    icon: LucideIcon;
};

function words(list: string) {
    return new RegExp(`(^|[-_.])(${list})\\d*($|[-_.])`);
}

// The first match wins, so "db-migrate" is a job and "api-worker" a worker.
const matchers: (ServiceRole & { pattern: RegExp })[] = [
    {
        id: 'job',
        label: 'job',
        icon: ListChecks,
        pattern: words('migrate|migrations?|migrator|seed|init|setup|backup'),
    },
    { id: 'worker', label: 'worker', icon: Cog, pattern: words('workers?|queue|consumer|celery') },
    { id: 'worker', label: 'cron', icon: Clock, pattern: words('cron|scheduler|beat') },
    {
        id: 'proxy',
        label: 'proxy',
        icon: Waypoints,
        pattern: words('proxy|caddy|traefik|haproxy|envoy|gateway|ingress'),
    },
    {
        id: 'cache',
        label: 'cache',
        icon: Zap,
        pattern: words('cache|redis|valkey|memcached|dragonfly|keydb'),
    },
    {
        id: 'database',
        label: 'database',
        icon: Database,
        pattern: words(
            'db|database|postgres|postgresql|postgis|pgvector|timescaledb|mysql|mariadb|mongo|mongodb|clickhouse',
        ),
    },
    // Also names that end in it, such as "caliai".
    { id: 'ai', label: 'ai', icon: Bot, pattern: /ai$|(^|[-_.])(ai|llm|ollama)($|[-_.])/ },
    { id: 'api', label: 'api', icon: Server, pattern: words('api|backend|server') },
    { id: 'web', label: 'web', icon: Globe, pattern: words('web|frontend|ui|site|nginx') },
];

const other: ServiceRole = { id: 'other', label: '', icon: Package };

// The image without its registry and owner: "ghcr.io/acme/api:1.2" is "api:1.2".
export function imageName(image: string) {
    return image.split('@')[0].split('/').at(-1) ?? image;
}

// Guesses what a service does. Its name is what the user chose, so it counts
// before the image: nginx serving a service called "web" is web.
export function serviceRole({ name, image }: Pick<Service, 'name' | 'image'>): ServiceRole {
    for (const text of [name, imageName(image).split(':')[0]]) {
        const match = matchers.find(({ pattern }) => pattern.test(text.toLowerCase()));
        if (match) return match;
    }
    return other;
}
