import { Check, CircleAlert, LoaderCircle } from 'lucide-react';
import { useHost } from '../../../hooks/useHost';
import { appLink } from '../../../routes/paths';
import type { Operation } from '../../../types/app.types';
import { formatWhen, operationLabels } from '../../../utils/format';

const statuses = {
    running: { label: 'In progress', icon: LoaderCircle, className: 'text-progressing' },
    succeeded: { label: 'Succeeded', icon: Check, className: 'text-healthy' },
    failed: { label: 'Failed', icon: CircleAlert, className: 'text-degraded' },
};

// Lists operations, each with a link to its app.
export default function ActivityList({ operations }: { operations: Operation[] }) {
    const host = useHost();
    if (operations.length === 0) return <p className="muted">Nothing recorded yet.</p>;

    return (
        <ul className="activity-list">
            {operations.map(({ id, app, action, status, startedAt }) => {
                const { label, icon: Icon, className } = statuses[status];
                return (
                    <li key={id}>
                        <Icon size={16} className={className} role="img" aria-label={label} />
                        <a href={appLink(host, app)}>{app}</a>
                        <span className="muted">{operationLabels[action]}</span>
                        <time className="activity-when muted" dateTime={startedAt}>
                            {formatWhen(startedAt)}
                        </time>
                    </li>
                );
            })}
        </ul>
    );
}
