import type {
  AppState,
  LocalDriverList,
  LocalInstallRequest,
  LocalInstallResult,
  PairingSession,
  PrintJob,
  PrintOptions,
} from './types'

interface WailsAppBindings {
  GetState: () => Promise<AppState>
  SetHostEnabled: (enabled: boolean) => Promise<void>
  RetryHost: () => Promise<void>
  StartPairing: () => Promise<PairingSession>
  CancelPairing: () => Promise<void>
  RevokeClient: (publicKey: string) => Promise<void>
  PairRemoteHost: (invite: string, pin: string, name: string) => Promise<unknown>
  RemoveRemoteHost: (hostId: string) => Promise<void>
  RefreshPrinters: () => Promise<void>
  SetPrinterShared: (printerId: string, enabled: boolean) => Promise<void>
  AddManualPrinter: (name: string, host: string, port: number, protocol: string, resourcePath: string) => Promise<void>
  RemoveManualPrinter: (id: string) => Promise<void>
  UpdateSettings: (deviceName: string, lanBroadcast: boolean) => Promise<void>
  QuickPrintBase64: (hostId: string, printerId: string, dataBase64: string, opts: PrintOptions) => Promise<PrintJob>
  ListLocalDrivers: (hostDriverHint: string) => Promise<LocalDriverList>
  InstallRemotePrinter: (req: LocalInstallRequest) => Promise<LocalInstallResult>
  UninstallLocalPrinter: (printerName: string, portName: string) => Promise<void>
  OpenLocalPrinterProperties: (printerName: string) => Promise<void>
  OpenAddDriverWizard: () => Promise<void>
  PrintLocalTestPage: (printerName: string) => Promise<void>
  GetRecentLogs: () => Promise<string[]>
}

interface WailsRuntime {
  EventsOn: (eventName: string, cb: () => void) => () => void
}

declare global {
  interface Window {
    go?: { main?: { App?: WailsAppBindings } }
    runtime?: WailsRuntime
  }
}

function getWailsApp(): WailsAppBindings | undefined {
  return typeof window !== 'undefined' ? window.go?.main?.App : undefined
}

export function normalizeState(raw?: Partial<AppState> | null): AppState {
  const hostStatus = raw?.hostStatus ?? { running: false, tailcatAddr: '' }
  const remoteHosts = Array.isArray(raw?.remoteHosts)
    ? raw.remoteHosts.map((h) => ({
        ...h,
        printers: Array.isArray(h?.printers)
          ? h.printers.map((p) => ({
              ...p,
              formats: Array.isArray(p?.formats) ? p.formats : [],
            }))
          : [],
      }))
    : []
  const localPrinters = Array.isArray(raw?.localPrinters)
    ? raw.localPrinters.map((p) => ({
        ...p,
        protocols: Array.isArray(p?.protocols) ? p.protocols : [],
        formats: Array.isArray(p?.formats) ? p.formats : [],
      }))
    : []

  return {
    version: raw?.version ?? '0.1.4',
    os: raw?.os ?? '',
    arch: raw?.arch ?? '',
    deviceName: raw?.deviceName ?? 'Printailcat',
    hostEnabled: Boolean(raw?.hostEnabled),
    lanBroadcast: Boolean(raw?.lanBroadcast),
    hostStatus: {
      running: Boolean(hostStatus.running),
      tailcatAddr: hostStatus.tailcatAddr ?? '',
      lastError: hostStatus.lastError,
    },
    pairing: raw?.pairing ?? null,
    localPrinters,
    trustedClients: Array.isArray(raw?.trustedClients) ? raw.trustedClients : [],
    remoteHosts,
    jobs: Array.isArray(raw?.jobs) ? raw.jobs : [],
  }
}

async function postJSON<T>(url: string, body?: unknown): Promise<T> {
  const res = await fetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: body !== undefined ? JSON.stringify(body) : '{}',
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new Error(data?.error || `请求失败 (${res.status})`)
  }
  return data as T
}

export const api = {
  isWails(): boolean {
    return Boolean(getWailsApp())
  },

  async getState(): Promise<AppState> {
    const w = getWailsApp()
    if (w) return normalizeState(await w.GetState())
    const res = await fetch('/api/state', { cache: 'no-store' })
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    return normalizeState(await res.json())
  },

  subscribe(onUpdate: (state?: AppState) => void): () => void {
    if (getWailsApp() && window.runtime?.EventsOn) {
      return window.runtime.EventsOn('state:changed', () => onUpdate())
    }
    const es = new EventSource('/api/events')
    es.addEventListener('state', (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data) as AppState
        onUpdate(normalizeState(parsed))
      } catch {
        onUpdate()
      }
    })
    return () => es.close()
  },

  async setHostEnabled(enabled: boolean): Promise<void> {
    const w = getWailsApp()
    if (w) return w.SetHostEnabled(enabled)
    await postJSON('/api/host/toggle', { enabled })
  },

  async retryHost(): Promise<void> {
    const w = getWailsApp()
    if (w) return w.RetryHost()
    await postJSON('/api/host/retry')
  },

  async startPairing(): Promise<PairingSession> {
    const w = getWailsApp()
    if (w) return w.StartPairing()
    return postJSON<PairingSession>('/api/pairing/start')
  },

  async cancelPairing(): Promise<void> {
    const w = getWailsApp()
    if (w) return w.CancelPairing()
    await postJSON('/api/pairing/cancel')
  },

  async revokeClient(publicKey: string): Promise<void> {
    const w = getWailsApp()
    if (w) return w.RevokeClient(publicKey)
    await postJSON('/api/clients/revoke', { publicKey })
  },

  async pairRemoteHost(invite: string, pin: string, name: string): Promise<void> {
    const w = getWailsApp()
    if (w) {
      await w.PairRemoteHost(invite, pin, name)
      return
    }
    await postJSON('/api/remote/pair', { invite, pin, name })
  },

  async removeRemoteHost(hostId: string): Promise<void> {
    const w = getWailsApp()
    if (w) return w.RemoveRemoteHost(hostId)
    await postJSON('/api/remote/remove', { hostId })
  },

  async refreshPrinters(): Promise<void> {
    const w = getWailsApp()
    if (w) return w.RefreshPrinters()
    await postJSON('/api/printers/refresh')
  },

  async setPrinterShared(printerId: string, enabled: boolean): Promise<void> {
    const w = getWailsApp()
    if (w) return w.SetPrinterShared(printerId, enabled)
    await postJSON('/api/printers/toggle', { printerId, enabled })
  },

  async addManualPrinter(name: string, host: string, port: number, protocol: string, resourcePath: string): Promise<void> {
    const w = getWailsApp()
    if (w) return w.AddManualPrinter(name, host, port, protocol, resourcePath)
    await postJSON('/api/printers/manual/add', { name, host, port, protocol, resourcePath })
  },

  async removeManualPrinter(id: string): Promise<void> {
    const w = getWailsApp()
    if (w) return w.RemoveManualPrinter(id)
    await postJSON('/api/printers/manual/remove', { id })
  },

  async updateSettings(deviceName: string, lanBroadcast: boolean): Promise<void> {
    const w = getWailsApp()
    if (w) return w.UpdateSettings(deviceName, lanBroadcast)
    await postJSON('/api/settings', { deviceName, lanBroadcast })
  },

  async quickPrint(hostId: string, printerId: string, file: File, opts: PrintOptions): Promise<PrintJob> {
    const buf = await file.arrayBuffer()
    const bytes = new Uint8Array(buf)
    let binary = ''
    const chunk = 0x8000
    for (let i = 0; i < bytes.length; i += chunk) {
      binary += String.fromCharCode(...bytes.subarray(i, i + chunk))
    }
    const base64 = btoa(binary)

    const w = getWailsApp()
    if (w) return w.QuickPrintBase64(hostId, printerId, base64, opts)
    return postJSON<PrintJob>('/api/print/quick', {
      hostId,
      printerId,
      dataBase64: base64,
      options: opts,
    })
  },

  async listLocalDrivers(hint = ''): Promise<LocalDriverList> {
    const w = getWailsApp()
    if (w) {
      const res = await w.ListLocalDrivers(hint)
      return { ...res, drivers: Array.isArray(res?.drivers) ? res.drivers : [] }
    }
    const res = await fetch(`/api/local/drivers?hint=${encodeURIComponent(hint)}`, { cache: 'no-store' })
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    const data = (await res.json()) as LocalDriverList
    return { ...data, drivers: Array.isArray(data?.drivers) ? data.drivers : [] }
  },

  async installRemotePrinter(req: LocalInstallRequest): Promise<LocalInstallResult> {
    const w = getWailsApp()
    if (w) return w.InstallRemotePrinter(req)
    return postJSON<LocalInstallResult>('/api/local/printers/install', req)
  },

  async uninstallLocalPrinter(printerName: string, portName: string): Promise<void> {
    const w = getWailsApp()
    if (w) return w.UninstallLocalPrinter(printerName, portName)
    await postJSON('/api/local/printers/uninstall', { printerName, portName })
  },

  async openLocalPrinterProperties(printerName: string): Promise<void> {
    const w = getWailsApp()
    if (w) return w.OpenLocalPrinterProperties(printerName)
    await postJSON('/api/local/printers/properties', { printerName })
  },

  async openAddDriverWizard(): Promise<void> {
    const w = getWailsApp()
    if (w) return w.OpenAddDriverWizard()
    await postJSON('/api/local/drivers/wizard', {})
  },

  async printLocalTestPage(printerName: string): Promise<void> {
    const w = getWailsApp()
    if (w) return w.PrintLocalTestPage(printerName)
    await postJSON('/api/local/printers/testpage', { printerName })
  },

  async getRecentLogs(): Promise<string[]> {
    const w = getWailsApp()
    if (w) return (await w.GetRecentLogs()) ?? []
    const res = await fetch('/api/logs', { cache: 'no-store' })
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    const data = (await res.json()) as { lines?: string[] }
    return Array.isArray(data?.lines) ? data.lines : []
  },
}
