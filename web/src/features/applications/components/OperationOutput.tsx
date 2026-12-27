import { useQueryClient } from '@tanstack/react-query';
import { RefreshCw, X } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { hostPath } from '../../../api/client';
import { hostKey } from '../../../api/queries';
import { openStream } from '../../../api/socket';
import { useHost } from '../../../hooks/useHost';
import { hostLink } from '../../../routes/paths';
import type { Operation, OperationMessage } from '../../../types/app.types';
import { formatWhen, operationLabels } from '../../../utils/format';

const statusText = { running: 'running…', succeeded: 'done', failed: 'failed' };
const statusChip = { running: 'progressing', succeeded: 'healthy', failed: 'degraded' };

// Streams the output of one operation, running or finished. Closing it, or
// leaving the page, does not stop the operation.
export default function OperationOutput({ id, onClose }: { id: number; onClose: () => void }) {
    const host = useHost();
    const queryClient = useQueryClient();
    const [operation, setOperation] = useState<Operation>();
    const [output, setOutput] = useState('');
    const [error, setError] = useState<string | null>(null);
    const [attempt, setAttempt] = useState(0);
    const box = useRef<HTMLPreElement>(null);

    useEffect(() => {
        let sawRunning = false;
        const stream = openStream(hostPath(host, 'operations', String(id), 'output'), {
            onOpen: () => {
                setOutput('');
                setError(null);
            },
            onMessage: ({ data }) => {
                const message = JSON.parse(data) as OperationMessage;
                setOperation(message.operation);
                setOutput((current) => current + message.output);
                if (message.operation.status === 'running') {
                    sawRunning = true;
                    return;
                }
                if (
                    message.operation.action === 'delete' &&
                    message.operation.status === 'succeeded' &&
                    sawRunning
                ) {
                    window.location.hash = hostLink(host);
                }
                // It just ended, which Docker events don't report.
                void queryClient.invalidateQueries({ queryKey: hostKey(host) });
            },
            onEnd: setError,
        });
        return () => stream.close();
    }, [host, id, attempt, queryClient]);

    useEffect(() => {
        if (box.current) box.current.scrollTop = box.current.scrollHeight;
    }, [output]);

    return (
        <section className="sticker widget log-pane" aria-labelledby="operation-heading">
            <header className="details-heading">
                <h2 id="operation-heading">
                    {operation ? operationLabels[operation.action] : 'Loading…'}
                </h2>
                {operation && (
                    <span className={`chip status-${statusChip[operation.status]}`} role="status">
                        {statusText[operation.status]}
                    </span>
                )}
                {operation && (
                    <time className="muted" dateTime={operation.startedAt}>
                        {formatWhen(operation.startedAt)}
                    </time>
                )}
                <button
                    className="round-button"
                    type="button"
                    aria-label="Close output"
                    onClick={onClose}
                >
                    <X size={18} aria-hidden="true" />
                </button>
            </header>
            <pre ref={box} className="code-box logs" role="region" aria-label="Output" tabIndex={0}>
                {output || (operation?.status === 'running' ? 'Waiting for output…' : 'No output.')}
            </pre>
            {error !== null && (
                <p className="pane-status" role="alert">
                    Output stream stopped: {error}.
                    <button
                        className="button button-white"
                        type="button"
                        onClick={() => setAttempt(attempt + 1)}
                    >
                        <RefreshCw size={16} aria-hidden="true" />
                        Reconnect
                    </button>
                </p>
            )}
        </section>
    );
}
