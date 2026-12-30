import { lazy } from 'react';
import type { ComponentType } from 'react';

const load = () => import('./components/ResourceGraph');
type Graph = ComponentType<Parameters<Awaited<ReturnType<typeof load>>['default']>[0]>;

const LazyGraph: Graph = lazy(load);
let loaded: Graph | undefined;

// Downloads the resource map's code before an app is opened.
export function preloadResourceGraph() {
    load().then(
        (module) => {
            loaded = module.default;
        },
        // Opening an app tries again, and shows the error if there is one.
        () => {},
    );
}

// React shows a lazy component's loading text for 300 ms even when its code is
// already here, so this returns the component itself then.
export function resourceGraph(): Graph {
    return loaded ?? LazyGraph;
}
