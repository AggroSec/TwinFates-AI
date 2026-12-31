// Every server response names the web build it serves (X-App-Version). The
// first one seen is the build this tab is running; a later, different one
// means the server has a newer build, and the tab should reload to get it.
export const APP_VERSION_HEADER = 'X-App-Version'

let loadedVersion: string | null = null
let newVersion = false
const listeners = new Set<() => void>()

export function noteAppVersion(res: Response): void {
  const version = res.headers.get(APP_VERSION_HEADER)
  if (!version) return
  if (loadedVersion === null) {
    loadedVersion = version
    return
  }
  if (version !== loadedVersion && !newVersion) {
    newVersion = true
    listeners.forEach((listener) => listener())
  }
}

/** Whether the server has a newer web build than this tab is running. */
export function newVersionAvailable(): boolean {
  return newVersion
}

export function onNewVersion(listener: () => void): () => void {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

export function resetAppVersionForTests(): void {
  loadedVersion = null
  newVersion = false
  listeners.clear()
}
