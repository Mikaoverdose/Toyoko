import { useQuery } from '@tanstack/react-query';
import { GitBranch } from 'lucide-react';
import { appQueries } from '../api/queries';
import QueryState from '../components/common/QueryState';
import { useHost } from '../hooks/useHost';
import { appLink } from '../routes/paths';

export default function RepositoriesPage() {
    const host = useHost();
    const { data: applications, error, refetch } = useQuery(appQueries.list(host));

    return (
        <main className="main-panel" id="main">
            <div className="section-heading">
                <span className="badge-icon">
                    <GitBranch size={22} aria-hidden="true" />
                </span>
                <h1>
                    <span className="highlight pop-word">Repositories</span>
                </h1>
            </div>
            <section className="sticker widget repositories" aria-labelledby="sources-heading">
                <h2 id="sources-heading">
                    <span className="highlight">Git sources</span>
                </h2>
                {applications ? (
                    <ul className="activity-list">
                        {applications.map((app) => (
                            <li key={app.id}>
                                <a href={appLink(host, app.id)}>{app.name}</a>
                                <code className="muted">{app.path || 'unknown'}</code>
                                <span className="chip activity-when">
                                    {app.branch || 'unknown'}
                                </span>
                            </li>
                        ))}
                    </ul>
                ) : (
                    <QueryState label="applications" error={error} onRetry={() => void refetch()} />
                )}
            </section>
        </main>
    );
}
