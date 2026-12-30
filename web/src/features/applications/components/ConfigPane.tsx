import { useQuery } from '@tanstack/react-query';
import { Eye, EyeOff } from 'lucide-react';
import { useState } from 'react';
import type { ReactNode } from 'react';
import { containerConfigQuery } from '../../../api/queries';
import QueryState from '../../../components/common/QueryState';
import { useHost } from '../../../hooks/useHost';
import { formatBytes, plural } from '../../../utils/format';

// Quotes the arguments that would otherwise read as several, or as none.
function commandLine(command: string[]) {
    return command.map((part) => (/^[^\s"']+$/.test(part) ? part : JSON.stringify(part))).join(' ');
}

function Section({
    title,
    empty,
    children,
}: {
    title: string;
    empty: boolean;
    children: ReactNode;
}) {
    return (
        <section>
            <h3>{title}</h3>
            {empty ? <p className="muted">None.</p> : children}
        </section>
    );
}

function EnvValue({ name, value }: { name: string; value: string }) {
    const [shown, setShown] = useState(false);
    const Icon = shown ? EyeOff : Eye;
    return (
        <li>
            <div>
                <code>{name}</code>
                <code className="muted">{shown ? value || '(empty)' : '••••••'}</code>
            </div>
            <button
                className="round-button"
                type="button"
                aria-label={`${shown ? 'Hide' : 'Show'} ${name}`}
                onClick={() => setShown(!shown)}
            >
                <Icon size={16} aria-hidden="true" />
            </button>
        </li>
    );
}

export default function ConfigPane({ id }: { id: string }) {
    const host = useHost();
    const { data: config, error, refetch } = useQuery(containerConfigQuery(host, id));
    if (!config) {
        return <QueryState label="config" error={error} onRetry={() => void refetch()} />;
    }

    return (
        <div className="detail-pane config-pane">
            <dl className="facts">
                <div>
                    <dt>Restart policy</dt>
                    <dd>
                        <code>{config.restart}</code>
                    </dd>
                </div>
                <div>
                    <dt>CPU limit</dt>
                    <dd>{config.cpus ? plural(config.cpus, 'core') : 'none'}</dd>
                </div>
                <div>
                    <dt>Memory limit</dt>
                    <dd>{config.memory ? formatBytes(config.memory) : 'none'}</dd>
                </div>
            </dl>
            <Section title="Command" empty={!config.command.length}>
                <pre className="code-box">{commandLine(config.command)}</pre>
            </Section>
            <Section title="Ports" empty={!config.ports.length}>
                <ul>
                    {config.ports.map((port) => (
                        <li key={port}>
                            <code>{port}</code>
                        </li>
                    ))}
                </ul>
            </Section>
            <Section title="Mounts" empty={!config.mounts.length}>
                <ul>
                    {config.mounts.map(({ type, source, target, readOnly }) => (
                        <li key={target}>
                            <div>
                                <code>{target}</code>
                                <code className="muted">{source}</code>
                            </div>
                            <span className="muted">
                                {type}
                                {readOnly && ', read-only'}
                            </span>
                        </li>
                    ))}
                </ul>
            </Section>
            <Section title="Environment" empty={!config.env.length}>
                <ul>
                    {config.env.map(({ name, value }) => (
                        <EnvValue key={name} name={name} value={value} />
                    ))}
                </ul>
            </Section>
        </div>
    );
}
