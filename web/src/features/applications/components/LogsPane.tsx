import { Download, RefreshCw } from 'lucide-react';
import { memo, useEffect, useRef, useState } from 'react';
import { containerStreamPath, openStream } from '../../../api/socket';
import { useHost } from '../../../hooks/useHost';
import type { LogLine } from '../../../types/app.types';

type Line = LogLine & { key: number };

const tails = ['100', '500', '2000'];
// Older lines are dropped so a chatty container can't fill the browser.
const maxLines = 5_000;
// Lines are drawn in batches; a busy container writes thousands a second.
const flushDelay = 100;

function clock(time: string) {
    return time && new Date(time).toLocaleTimeString();
}

const LogRow = memo(function LogRow({ line, times }: { line: Line; times: boolean }) {
    return (
        <div title={line.stream}>
            {times && (
                <time className="muted" dateTime={line.time}>
                    {clock(line.time)}{' '}
                </time>
            )}
            {line.text || ' '}
        </div>
    );
});

export default function LogsPane({ id, name }: { id: string; name: string }) {
    const host = useHost();
    const [lines, setLines] = useState<Line[]>([]);
    const [tail, setTail] = useState('500');
    const [attempt, setAttempt] = useState(0);
    // undefined while streaming, null after a normal end, else the error.
    const [ended, setEnded] = useState<string | null>();
    const [search, setSearch] = useState('');
    const [times, setTimes] = useState(false);
    const [follow, setFollow] = useState(true);
    const box = useRef<HTMLDivElement>(null);

    useEffect(() => {
        let pending: Line[] = [];
        let key = 0;
        let timer: ReturnType<typeof setTimeout> | undefined;
        const flush = () => {
            timer = undefined;
            const added = pending;
            pending = [];
            setLines((current) => [...current, ...added].slice(-maxLines));
        };
        const stream = openStream(containerStreamPath(host, id, 'logs', { tail }), {
            onOpen: () => {
                setLines([]);
                setEnded(undefined);
            },
            onMessage: ({ data }) => {
                pending.push({ ...(JSON.parse(data) as LogLine), key: key++ });
                timer ??= setTimeout(flush, flushDelay);
            },
            onEnd: setEnded,
        });
        return () => {
            clearTimeout(timer);
            stream.close();
        };
    }, [host, id, tail, attempt]);

    const query = search.toLowerCase();
    const shown = query ? lines.filter(({ text }) => text.toLowerCase().includes(query)) : lines;

    useEffect(() => {
        if (follow && box.current) box.current.scrollTop = box.current.scrollHeight;
    }, [follow, shown.length, lines, times]);

    function download() {
        const text = shown.map((line) => `${line.time} ${line.stream} ${line.text}\n`).join('');
        const url = URL.createObjectURL(new Blob([text], { type: 'text/plain' }));
        const link = document.createElement('a');
        link.href = url;
        link.download = `${name}.log`;
        link.click();
        URL.revokeObjectURL(url);
    }

    return (
        <div className="log-pane">
            <div className="log-toolbar">
                <input
                    type="search"
                    aria-label="Search logs"
                    placeholder="Search logs…"
                    value={search}
                    onChange={(event) => setSearch(event.target.value)}
                />
                <button
                    className={`button ${follow ? '' : 'button-white'}`}
                    type="button"
                    aria-pressed={follow}
                    onClick={() => setFollow(!follow)}
                >
                    {follow && <span className="follow-dot" aria-hidden="true" />}Follow
                </button>
                <button
                    className="round-button"
                    type="button"
                    aria-label="Download shown lines"
                    title="Download shown lines"
                    disabled={!shown.length}
                    onClick={download}
                >
                    <Download size={18} aria-hidden="true" />
                </button>
            </div>
            <div className="log-toolbar">
                <label className="pane-option">
                    Last
                    <select value={tail} onChange={(event) => setTail(event.target.value)}>
                        {tails.map((count) => (
                            <option key={count} value={count}>
                                {count} lines
                            </option>
                        ))}
                    </select>
                </label>
                <label className="pane-option">
                    <input
                        type="checkbox"
                        checked={times}
                        onChange={(event) => setTimes(event.target.checked)}
                    />
                    Times
                </label>
                {query && (
                    <span className="muted">
                        {shown.length} of {lines.length}
                    </span>
                )}
            </div>
            <div
                ref={box}
                className="code-box logs"
                role="region"
                aria-label={`Logs of ${name}`}
                tabIndex={0}
                // Scrolling up pauses following; scrolling back down resumes it.
                onScroll={({ currentTarget: el }) =>
                    setFollow(el.scrollHeight - el.scrollTop - el.clientHeight < 24)
                }
            >
                {shown.map((line) => (
                    <LogRow key={line.key} line={line} times={times} />
                ))}
                {!shown.length && (
                    <p className="muted">{query ? 'No lines match.' : 'No log lines yet.'}</p>
                )}
            </div>
            {ended !== undefined && (
                <p className="pane-status" role="status">
                    {ended === null
                        ? 'The container stopped, so the log ended.'
                        : `Log stream stopped: ${ended}.`}
                    {ended !== null && (
                        <button
                            className="button button-white"
                            type="button"
                            onClick={() => setAttempt(attempt + 1)}
                        >
                            <RefreshCw size={16} aria-hidden="true" />
                            Reconnect
                        </button>
                    )}
                </p>
            )}
        </div>
    );
}
