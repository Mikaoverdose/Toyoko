import { FitAddon } from '@xterm/addon-fit';
import { Terminal } from '@xterm/xterm';
import '@xterm/xterm/css/xterm.css';
import { RefreshCw } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { containerStreamPath, openStream } from '../../../api/socket';
import { useHost } from '../../../hooks/useHost';

const shells = ['sh', 'bash'];
const resizeDelay = 100;

export default function TerminalPane({ id, name }: { id: string; name: string }) {
    const host = useHost();
    const [shell, setShell] = useState('sh');
    const [attempt, setAttempt] = useState(0);
    // undefined while connected, null after the shell exits, else the error.
    const [ended, setEnded] = useState<string | null>();
    const box = useRef<HTMLDivElement>(null);

    useEffect(() => {
        const target = box.current;
        if (!target) return;
        const token = (color: string) => getComputedStyle(target).getPropertyValue(color).trim();
        const terminal = new Terminal({
            fontFamily: token('--font-mono'),
            fontSize: 12,
            cursorBlink: true,
            // Shells assume a dark background; keep their colors readable on paper.
            minimumContrastRatio: 4.5,
            theme: {
                background: token('--color-paper'),
                foreground: token('--color-dark'),
                cursor: token('--color-accent'),
                cursorAccent: token('--color-paper'),
                selectionBackground: token('--color-fill'),
            },
        });
        const fit = new FitAddon();
        terminal.loadAddon(fit);
        terminal.open(target);
        fit.fit();

        const stream = openStream(
            containerStreamPath(host, id, 'terminal', {
                shell,
                cols: String(terminal.cols),
                rows: String(terminal.rows),
            }),
            {
                onOpen: () => {
                    setEnded(undefined);
                    terminal.focus();
                },
                onMessage: ({ data }) => terminal.write(new Uint8Array(data as ArrayBuffer)),
                onEnd: (error) => {
                    terminal.options.disableStdin = true;
                    setEnded(error);
                },
            },
        );
        const encoder = new TextEncoder();
        terminal.onData((keys) => stream.send(encoder.encode(keys)));
        terminal.onResize(({ cols, rows }) => stream.send(JSON.stringify({ cols, rows })));

        let timer: ReturnType<typeof setTimeout> | undefined;
        const resize = new ResizeObserver(() => {
            clearTimeout(timer);
            timer = setTimeout(() => fit.fit(), resizeDelay);
        });
        resize.observe(target);

        return () => {
            clearTimeout(timer);
            resize.disconnect();
            stream.close();
            terminal.dispose();
        };
    }, [host, id, shell, attempt]);

    return (
        <div className="log-pane">
            <div className="log-toolbar">
                <label className="pane-option">
                    Shell
                    <select value={shell} onChange={(event) => setShell(event.target.value)}>
                        {shells.map((option) => (
                            <option key={option}>{option}</option>
                        ))}
                    </select>
                </label>
            </div>
            <div className="code-box terminal-box" role="group" aria-label={`Terminal in ${name}`}>
                <div ref={box} />
            </div>
            {ended !== undefined && (
                <p className="pane-status" role="status">
                    {ended === null ? 'The shell ended.' : `Terminal closed: ${ended}.`}
                    <button
                        className="button button-white"
                        type="button"
                        onClick={() => setAttempt(attempt + 1)}
                    >
                        <RefreshCw size={16} aria-hidden="true" />
                        New session
                    </button>
                </p>
            )}
        </div>
    );
}
