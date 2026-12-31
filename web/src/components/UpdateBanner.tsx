import { useSyncExternalStore } from 'react'
import { newVersionAvailable, onNewVersion } from '../api/version'

// Shown once the server has a newer web build than this tab is running, so a
// long-open tab (or a phone that kept the page) doesn't play on old code.
export function UpdateBanner() {
  const available = useSyncExternalStore(onNewVersion, newVersionAvailable)
  if (!available) return null
  return (
    <div className="update-banner" role="status">
      <span>A new version of the app is available.</span>
      <button type="button" onClick={() => window.location.reload()}>
        Reload
      </button>
    </div>
  )
}
