// Pages about one host live under #/h/<host>/, so a link always opens the
// same host. '' is the Applications page.
export type HostPage =
    '' | 'dashboard' | 'containers' | 'images' | 'volumes' | 'networks' | 'repositories';

export function hostLink(host: string, page: HostPage = '') {
    return `#/h/${encodeURIComponent(host)}/${page}`;
}

export function appLink(host: string, id: string) {
    return `#/h/${encodeURIComponent(host)}/apps/${encodeURIComponent(id)}`;
}

export type Route = {
    // null for pages about no particular host.
    host: string | null;
    // The app on an app's page, else null.
    app: string | null;
    page: string;
};

function decode(part: string) {
    try {
        return decodeURIComponent(part);
    } catch {
        return '';
    }
}

export function parseRoute(route: string): Route {
    const [, first = '', host = '', page = '', app] = route.split('/');
    if (first !== 'h') return { host: null, app: null, page: first };
    if (page === 'apps' && app) return { host: decode(host), app: decode(app), page: '' };
    return { host: decode(host), app: null, page };
}
