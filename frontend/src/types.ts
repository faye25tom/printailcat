export type PrinterKind =
  | 'usb_local'
  | 'windows_shared'
  | 'cups'
  | 'lan_ipp'
  | 'lan_raw'

export interface PrinterInfo {
  id: string
  name: string
  driver?: string
  location?: string
  kind: PrinterKind
  status: 'idle' | 'printing' | 'offline' | string
  isDefault: boolean
  enabled: boolean
  manual?: boolean
  targetHost?: string
  targetPort?: number
  resourcePath?: string
  protocols: string[]
  formats: string[]
  colorSupported: boolean
  duplexSupported: boolean
}

export interface HostStatus {
  running: boolean
  tailcatAddr: string
  lastError?: string
}

export interface PairingSession {
  pin: string
  uri: string
  qrCodeData: string
  tailcatAddr: string
  deviceName: string
  createdAt: string
  expiresAt: string
}

export interface TrustedClient {
  publicKey: string
  name: string
  pairedAt: string
  lastSeen?: string
}

export interface RemotePrinterView {
  id: string
  name: string
  driver?: string
  location?: string
  kind: PrinterKind
  status: string
  protocol: string
  resourcePath: string
  virtualPort: number
  rawVirtualPort?: number
  formats: string[]
  colorSupported: boolean
  duplexSupported: boolean
  hostId: string
  hostName: string
  localPort: number
  localUrl: string
  localRawPort?: number
  localRawAddr?: string
  mdnsPublished: boolean
  installedLocalName?: string
  installedPortName?: string
}

export interface LocalDriverList {
  drivers: string[]
  hasMicrosoftPdf: boolean
  microsoftPdfDriver?: string
  hasMicrosoftIpp: boolean
  matchedVendorDriver?: string
  suggestedDriver?: string
  supportsNativeWizard: boolean
  os: string
}

export interface LocalInstallRequest {
  hostId: string
  printerId: string
  printerName: string
  mode: 'pdf' | 'raw' | 'ipp'
  driverName: string
  infPath?: string
  localPort?: number
  localRawPort?: number
  resourcePath?: string
  setDefault?: boolean
}

export interface LocalInstallResult {
  printerName: string
  portName: string
  driverName: string
  mode: string
  message: string
}

export interface RemoteHostView {
  id: string
  name: string
  tailcatAddr: string
  enabled: boolean
  status: 'connected' | 'connecting' | 'offline' | string
  latencyMs: number
  lastError?: string
  lastSync?: string
  printers: RemotePrinterView[]
}

export interface PrintJob {
  id: string
  printerId: string
  printerName: string
  jobName: string
  source: string
  direction: 'incoming' | 'outgoing' | string
  format: string
  sizeBytes: number
  pages: number
  status: string
  error?: string
  createdAt: string
  updatedAt: string
}

export interface PrintOptions {
  jobName: string
  copies: number
  duplex: 'one-sided' | 'two-sided-long-edge' | 'two-sided-short-edge'
  colorMode: 'color' | 'monochrome'
  orientation: 'portrait' | 'landscape'
  media: string
  format: string
}

export interface AppState {
  version: string
  os: string
  arch: string
  deviceName: string
  hostEnabled: boolean
  lanBroadcast: boolean
  hostStatus: HostStatus
  pairing: PairingSession | null
  localPrinters: PrinterInfo[]
  trustedClients: TrustedClient[]
  remoteHosts: RemoteHostView[]
  jobs: PrintJob[]
}
