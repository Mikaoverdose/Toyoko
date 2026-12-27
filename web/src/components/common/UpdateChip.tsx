import { ArrowUpCircle } from 'lucide-react';

export default function UpdateChip() {
    return (
        <span className="chip status-outofsync">
            <ArrowUpCircle size={14} aria-hidden="true" />
            Update available
        </span>
    );
}
