import { RefreshCw } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { containerStreamPath, openStream } from '../../../api/socket';
import { useHost } from '../../../hooks/useHost';
import type { StatsSample } from '../../../types/app.types';
import { formatBytes } from '../../../utils/format';
import { createSparkline } from '../../../utils/sparkline';

export default function StatsPane({ id }: { id: string }) {
    const host = useHost();
    const [latest, setLatest] = useState<StatsSample>();
    const [attempt, setAttempt] = useState(0);
    // undefined while streaming, null after a normal end, else the error.
    const [ended, setEnded] = useState<string | null>();
    const cpu = useRef<HTMLDivElement>(null);
    const memory = useRef<HTMLDivElement>(null);
    const network = useRef<HTMLDivElement>(null);

    useEffect(() => {
        if (!cpu.current || !memory.current || !network.current) return;
        const cpuChart = createSparkline(cpu.current, ['--color-accent'], 5);
        const memoryChart = createSparkline(memory.current, ['--color-accent'], 1024 * 1024);
        const networkChart = createSparkline(
            network.current,
            ['--color-accent', '--color-deep'],
            1024,
        );
        const stream = openStream(containerStreamPath(host, id, 'stats'), {
            onOpen: () => setEnded(undefined),
            onMessage: ({ data }) => {
                const sample = JSON.parse(data) as StatsSample;
                const seconds = sample.time / 1000;
                cpuChart.push(seconds, sample.cpu);
                memoryChart.push(seconds, sample.memory);
                networkChart.push(seconds, sample.networkRx, sample.networkTx);
                setLatest(sample);
            },
            onEnd: setEnded,
        });
        return () => {
            stream.close();
            cpuChart.destroy();
            memoryChart.destroy();
            networkChart.destroy();
        };
    }, [host, id, attempt]);

    return (
        <div className="stats-pane">
            <section>
                <h3>
                    CPU <strong>{latest ? `${latest.cpu.toFixed(1)}%` : '—'}</strong>
                </h3>
                <div ref={cpu} aria-hidden="true" />
            </section>
            <section>
                <h3>
                    Memory{' '}
                    <strong>
                        {latest
                            ? `${formatBytes(latest.memory)} of ${formatBytes(latest.memoryLimit)}`
                            : '—'}
                    </strong>
                </h3>
                <div ref={memory} aria-hidden="true" />
            </section>
            <section>
                <h3>
                    Network{' '}
                    <strong>
                        {latest ? (
                            <>
                                <span className="line-in">↓ {formatBytes(latest.networkRx)}/s</span>{' '}
                                <span className="line-out">
                                    ↑ {formatBytes(latest.networkTx)}/s
                                </span>
                            </>
                        ) : (
                            '—'
                        )}
                    </strong>
                </h3>
                <div ref={network} aria-hidden="true" />
            </section>
            {ended === undefined ? (
                <p className="muted">
                    {latest
                        ? 'Last 2 minutes. 100% CPU is one full core.'
                        : 'Waiting for the first sample…'}
                </p>
            ) : (
                <p className="pane-status" role="status">
                    Stats stopped{ended && `: ${ended}`}.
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
        </div>
    );
}
