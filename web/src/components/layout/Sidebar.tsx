import { Boxes, GitBranch, LayoutGrid, SlidersHorizontal } from 'lucide-react'
import Doodle from '../common/Doodle'

const navigation = [
  { label: 'Applications', href: '#/', icon: LayoutGrid },
  { label: 'Containers', href: '#/containers', icon: Boxes },
  { label: 'Repositories', href: '#/repositories', icon: GitBranch },
  { label: 'Settings', href: '#/settings', icon: SlidersHorizontal },
]

export default function Sidebar({ page, onNavigate }: { page: string; onNavigate: () => void }) {
  return (
    <nav className="sticker sidebar" aria-label="Main navigation">
      {navigation.map(({ label, href, icon: Icon }) => (
        <a href={href} key={href} aria-current={page === href ? 'page' : undefined} onClick={onNavigate}>
          <Icon size={18} aria-hidden="true" />{label}
        </a>
      ))}
      <Doodle motif="mug" className="sidebar-mug" />
      <Doodle motif="plant" className="sidebar-plant" />
      <Doodle motif="sparkle" className="sidebar-sparkle" />
    </nav>
  )
}
