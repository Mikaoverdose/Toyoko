import * as Tabs from '@radix-ui/react-tabs'
import { useQuery } from '@tanstack/react-query'
import { Box, X } from 'lucide-react'
import { useState } from 'react'
import { containerQueries } from '../../../api/queries'
import { appLink } from '../../../routes/paths'
import QueryState from '../../../components/common/QueryState'
import StatusChip from '../../../components/common/StatusChip'
import type { Container } from '../../../types/app.types'
import ContainerActions from './ContainerActions'

const logTabs = ['Summary', 'Logs', 'Events', 'Stats', 'Inspect'] as const

// Docker reports never-set times as the zero time.
function formatTime(value: string | undefined) {
  if (!value || value.startsWith('0001-')) return null
  return new Date(value).toLocaleString()
}

export default function ContainerDetails({ container, onClose }: {
  container: Container
  onClose: () => void
}) {
  const { data: detail, error, refetch } = useQuery(containerQueries.detail(container.id))
  const health = detail?.health ?? container.health
  const failing = health === 'degraded'
  const state = detail?.state ?? 'unknown'
  const started = formatTime(detail?.startedAt)
  const finished = formatTime(detail?.finishedAt)
  const network = detail?.networks.join(', ') || '—'
  const [view, setView] = useState<string>('Summary')

  return (
    <aside className="sticker widget container-details" aria-labelledby="container-details-title" id="container-details" tabIndex={-1}>
      <header className="details-heading">
        <span className={`small-icon ${failing ? 'status-degraded' : ''}`}><Box size={17} aria-hidden="true" /></span>
        <h2 id="container-details-title"><code>{container.name}</code></h2>
        <button className="round-button" type="button" aria-label="Close details" onClick={onClose}><X size={18} aria-hidden="true" /></button>
      </header>
      <div className="chips">
        <StatusChip status={health} />
        {detail && detail.restartCount > 0 && <span className="note">restarted {detail.restartCount}×</span>}
      </div>
      {detail && <ContainerActions id={detail.id} name={detail.name} state={detail.state} onRemoved={onClose} />}
      <dl className="facts detail-facts">
        <div><dt>Image</dt><dd><code>{detail?.image ?? '—'}</code></dd></div>
        <div><dt>State</dt><dd><strong>{container.status || state}</strong></dd></div>
        <div><dt>Last exit</dt><dd>{state !== 'running' && finished ? `code ${detail?.exitCode} · ${finished}` : '—'}</dd></div>
        <div><dt>Network</dt><dd><code>{network}</code></dd></div>
      </dl>
      <Tabs.Root value={view} onValueChange={setView} className="tab-stack">
        <Tabs.List className="tab-list tab-list-small" aria-label="Container views">
          {logTabs.map((tab) => <Tabs.Trigger className="tab-button" key={tab} value={tab}>{tab}</Tabs.Trigger>)}
        </Tabs.List>
        <Tabs.Content value="Summary" className="detail-pane">
          {detail ? (detail.app
            ? <p>{container.name} is {state} in service <code>{detail.service}</code> of <a href={appLink(detail.app)}><code>{detail.app}</code></a>.</p>
            : <p>{container.name} is {state}. It is a standalone container, not part of a compose app.</p>)
            : <QueryState label="container details" error={error} onRetry={() => void refetch()} />}
        </Tabs.Content>
        <Tabs.Content value="Logs" className="detail-pane">
          <p className="muted">Logs are not available yet.</p>
        </Tabs.Content>
        <Tabs.Content value="Events" className="detail-pane">
          <ul className="activity-list">
            {state !== 'running' && finished && <li><span>Exited with code {detail?.exitCode}</span><time className="activity-when muted">{finished}</time></li>}
            {started && <li><span>Container started</span><time className="activity-when muted">{started}</time></li>}
            {!started && !finished && <li className="muted">No events recorded.</li>}
          </ul>
        </Tabs.Content>
        <Tabs.Content value="Stats" className="detail-pane">
          <dl className="facts detail-facts">
            <div><dt>CPU (sample)</dt><dd>{failing ? '—' : '1.2%'}</dd></div>
            <div><dt>Memory (sample)</dt><dd>{failing ? '—' : '42 MiB'}</dd></div>
          </dl>
        </Tabs.Content>
        <Tabs.Content value="Inspect">
          <pre className="code-box inspect">{JSON.stringify(detail ?? { name: container.name, status: container.status }, null, 2)}</pre>
        </Tabs.Content>
      </Tabs.Root>
    </aside>
  )
}
