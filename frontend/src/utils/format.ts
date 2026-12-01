import { PrinterKind } from '../types'

export function kindLabel(kind: PrinterKind): string {
  switch (kind) {
    case 'usb_local':
      return '本机 / USB'
    case 'windows_shared':
      return 'Windows 共享'
    case 'cups':
      return 'CUPS 本机'
    case 'lan_ipp':
      return '局域网 IPP'
    case 'lan_raw':
      return '局域网 RAW'
    default:
      return kind
  }
}

export function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / (1024 * 1024)).toFixed(2)} MB`
}

export function formatTime(iso?: string): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  })
}
