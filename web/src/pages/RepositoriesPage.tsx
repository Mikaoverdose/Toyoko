import { GitBranch } from 'lucide-react'
import { appLink } from '../routes/paths'
import { applications } from '../services/mockData'

export default function RepositoriesPage() {
  return (
    <main className="main-panel" id="main">
      <div className="section-heading">
        <span className="badge-icon"><GitBranch size={22} aria-hidden="true" /></span>
        <h1><span className="highlight pop-word">Repositories</span></h1>
      </div>
      <section className="sticker widget repositories" aria-labelledby="sources-heading">
        <h2 id="sources-heading"><span className="highlight">Git sources</span></h2>
        <ul className="activity-list">
          {applications.map((app) => (
            <li key={app.id}>
              <a href={appLink(app.id)}>{app.name}</a><code className="muted">{app.path}</code>
              <span className="chip activity-when">{app.branch}</span>
            </li>
          ))}
        </ul>
      </section>
    </main>
  )
}
