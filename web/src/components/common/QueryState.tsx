import { CircleAlert } from 'lucide-react';

// Loading and error placeholder for a query-backed panel.
export default function QueryState({
    label,
    error,
    onRetry,
}: {
    label: string;
    error: Error | null;
    onRetry: () => void;
}) {
    if (!error)
        return (
            <p className="sticker empty-state" role="status">
                Loading {label}…
            </p>
        );

    return (
        <div className="sticker empty-state" role="alert">
            <CircleAlert size={24} className="text-degraded" aria-hidden="true" />
            <p>
                Could not load {label}: {error.message}
            </p>
            <button className="button button-white" type="button" onClick={onRetry}>
                Try again
            </button>
        </div>
    );
}
