import { Component } from 'react';
import type { ReactNode } from 'react';

// Keeps a crash in a heavy panel (graph, charts, terminal) from blanking the app.
export default class PanelBoundary extends Component<
    { message: string; children: ReactNode },
    { failed: boolean }
> {
    state = { failed: false };

    static getDerivedStateFromError() {
        return { failed: true };
    }

    render() {
        return this.state.failed ? (
            <p className="sticker empty-state" role="alert">
                {this.props.message}
            </p>
        ) : (
            this.props.children
        );
    }
}
