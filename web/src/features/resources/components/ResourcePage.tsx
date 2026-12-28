import { SearchX } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import QueryState from '../../../components/common/QueryState';

// The frame of the Images, Volumes and Networks pages: title, buttons, and a
// table that is only drawn when there are rows.
export default function ResourcePage({
    icon: Icon,
    title,
    actions,
    query,
    columns,
    rowActions = false,
    children,
    onClearSearch,
}: {
    icon: LucideIcon;
    title: string;
    actions: ReactNode;
    query: { data: unknown; error: Error | null; refetch: () => unknown };
    columns: string[];
    // Rows end with a cell of buttons.
    rowActions?: boolean;
    children: ReactNode[];
    // Set while a search is active.
    onClearSearch?: () => void;
}) {
    return (
        <main className="main-panel" id="main">
            <div className="detail-title">
                <div className="section-heading">
                    <span className="badge-icon">
                        <Icon size={22} aria-hidden="true" />
                    </span>
                    <h1>
                        <span className="highlight pop-word">{title}</span>
                    </h1>
                </div>
                <div className="detail-actions">{actions}</div>
            </div>
            {!query.data ? (
                <QueryState
                    label={title.toLowerCase()}
                    error={query.error}
                    onRetry={() => void query.refetch()}
                />
            ) : children.length === 0 ? (
                <div className="sticker empty-state">
                    <SearchX size={24} aria-hidden="true" />
                    <p>
                        No {title.toLowerCase()} {onClearSearch ? 'match this search' : 'here'}.
                    </p>
                    {onClearSearch && (
                        <button
                            className="button button-white"
                            type="button"
                            onClick={onClearSearch}
                        >
                            Clear search
                        </button>
                    )}
                </div>
            ) : (
                <div className="sticker container-table resource-table">
                    <table>
                        <thead>
                            <tr>
                                {columns.map((column) => (
                                    <th scope="col" key={column}>
                                        {column}
                                    </th>
                                ))}
                                {rowActions && (
                                    <th scope="col">
                                        <span className="sr-only">Actions</span>
                                    </th>
                                )}
                            </tr>
                        </thead>
                        <tbody>{children}</tbody>
                    </table>
                </div>
            )}
        </main>
    );
}
