import { SlidersHorizontal } from 'lucide-react'
import ThemePicker from '../components/common/ThemePicker'
import type { Theme } from '../config/themes'

export default function SettingsPage({ theme, onThemeChange }: { theme: Theme; onThemeChange: (theme: Theme) => void }) {
  return (
    <main className="main-panel" id="main">
      <div className="section-heading">
        <span className="badge-icon"><SlidersHorizontal size={22} aria-hidden="true" /></span>
        <h1><span className="highlight pop-word">Settings</span></h1>
      </div>
      <section className="sticker widget settings" aria-labelledby="appearance-heading">
        <h2 id="appearance-heading"><span className="highlight">Appearance</span></h2>
        <ThemePicker theme={theme} onChange={onThemeChange} showLabels />
      </section>
    </main>
  )
}
