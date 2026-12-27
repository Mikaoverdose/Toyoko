import { hostPath } from './client';

export type StreamOptions = {
    onOpen?: () => void;
    onMessage: (event: MessageEvent) => void;
    // Called once when the server ends the stream or the connection drops.
    // error is null when it ended normally, e.g. because the container stopped.
    onEnd: (error: string | null) => void;
};

// Opens a Toyoko WebSocket. After close() no callback runs anymore. Opening
// waits a tick so StrictMode's extra mount never reaches the server.
export function openStream(path: string, { onOpen, onMessage, onEnd }: StreamOptions) {
    let socket: WebSocket | undefined;
    const timer = setTimeout(() => {
        const scheme = location.protocol === 'https:' ? 'wss' : 'ws';
        socket = new WebSocket(`${scheme}://${location.host}${path}`);
        socket.binaryType = 'arraybuffer';
        socket.onopen = () => onOpen?.();
        socket.onmessage = onMessage;
        socket.onclose = ({ code, reason }) =>
            onEnd(code === 1000 ? null : reason || 'connection lost');
    });

    return {
        send(data: string | Uint8Array<ArrayBuffer>) {
            if (socket?.readyState === WebSocket.OPEN) socket.send(data);
        },
        close() {
            clearTimeout(timer);
            if (!socket) return;
            socket.onopen = socket.onmessage = socket.onclose = null;
            socket.close();
        },
    };
}

export function containerStreamPath(
    host: string,
    id: string,
    stream: 'logs' | 'stats' | 'terminal',
    params: Record<string, string> = {},
) {
    return `${hostPath(host, 'containers', id, stream)}?${new URLSearchParams(params)}`;
}
