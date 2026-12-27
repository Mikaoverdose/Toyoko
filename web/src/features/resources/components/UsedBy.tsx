// The containers that use something, or that nothing does.
export default function UsedBy({ names }: { names: string[] }) {
    return names.length ? (
        names.map((name) => <code key={name}>{name}</code>)
    ) : (
        <span className="muted">unused</span>
    );
}
