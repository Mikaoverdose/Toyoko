export default function NotFoundPage() {
    return (
        <main className="main-panel" id="main">
            <div className="sticker empty-state">
                <h1>Nothing here</h1>
                <p>This page, app or host does not exist.</p>
                <a className="button" href="#/">
                    Back to applications
                </a>
            </div>
        </main>
    );
}
