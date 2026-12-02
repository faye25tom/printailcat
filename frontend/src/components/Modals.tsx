import React, { useEffect, useMemo, useState } from 'react'
import { FileUp, HardDriveDownload, RefreshCw, Wrench, X } from 'lucide-react'
import { api } from '../api'
import { LocalDriverList, LocalInstallRequest, PrintOptions, RemotePrinterView } from '../types'

interface PairModalProps {
  onClose: () => void
  onSubmit: (invite: string, pin: string, name: string) => Promise<void>
}

export const PairHostModal: React.FC<PairModalProps> = ({ onClose, onSubmit }) => {
  const [invite, setInvite] = useState('')
  const [pin, setPin] = useState('')
  const [name, setName] = useState('')
  const [loading, setLoading] = useState(false)
  const [err, setErr] = useState('')

  const needsManualPin = invite.trim().startsWith('tc') && !invite.includes('pin=')

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setErr('')
    setLoading(true)
    try {
      await onSubmit(invite.trim(), pin.trim(), name.trim())
      onClose()
    } catch (error) {
      setErr(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4 backdrop-blur-sm">
      <div className="w-full max-w-md rounded-2xl bg-white p-6 shadow-xl">
        <div className="flex items-center justify-between">
          <h3 className="text-lg font-semibold text-slate-900">配对远端打印主机</h3>
          <button onClick={onClose} className="rounded-lg p-1 text-slate-400 hover:bg-slate-100">
            <X className="h-5 w-5" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="mt-4 space-y-4">
          <div>
            <label className="block text-xs font-medium text-slate-700">邀请链接或 Tailcat 地址</label>
            <textarea
              rows={3}
              required
              placeholder="printailcat://pair?addr=tc...&pin=123456 或直接粘贴 tc... 地址"
              value={invite}
              onChange={(e) => setInvite(e.target.value)}
              className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2 font-mono text-xs focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-100"
            />
          </div>

          {(needsManualPin || pin !== '') && (
            <div>
              <label className="block text-xs font-medium text-slate-700">6 位配对 PIN 码</label>
              <input
                type="text"
                maxLength={6}
                required={needsManualPin}
                placeholder="例如 123456"
                value={pin}
                onChange={(e) => setPin(e.target.value)}
                className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2 font-mono text-sm tracking-widest focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-100"
              />
            </div>
          )}

          <div>
            <label className="block text-xs font-medium text-slate-700">主机备注名称（可选）</label>
            <input
              type="text"
              placeholder="例如：家里书房 / 办公室"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-100"
            />
          </div>

          {err && <div className="rounded-lg bg-rose-50 px-3 py-2 text-xs text-rose-700">{err}</div>}

          <div className="flex justify-end gap-2 pt-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={loading}
              className="rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-700 disabled:opacity-50"
            >
              {loading ? '正在 P2P 握手…' : '连接并配对'}
            </button>
          </div>
        </form>
      </div>
    </div>
  )
}

interface QuickPrintModalProps {
  printer: RemotePrinterView
  onClose: () => void
  onSubmit: (file: File, opts: PrintOptions) => Promise<void>
}

export const QuickPrintModal: React.FC<QuickPrintModalProps> = ({ printer, onClose, onSubmit }) => {
  const [file, setFile] = useState<File | null>(null)
  const [copies, setCopies] = useState(1)
  const [colorMode, setColorMode] = useState<'color' | 'monochrome'>('color')
  const [duplex, setDuplex] = useState<'one-sided' | 'two-sided-long-edge' | 'two-sided-short-edge'>('one-sided')
  const [loading, setLoading] = useState(false)
  const [err, setErr] = useState('')

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!file) return
    setErr('')
    setLoading(true)
    try {
      await onSubmit(file, {
        jobName: file.name,
        copies,
        colorMode,
        duplex,
        orientation: 'portrait',
        media: 'iso_a4_210x297mm',
        format: file.type || '',
      })
      onClose()
    } catch (error) {
      setErr(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4 backdrop-blur-sm">
      <div className="w-full max-w-md rounded-2xl bg-white p-6 shadow-xl">
        <div className="flex items-center justify-between">
          <div>
            <h3 className="text-lg font-semibold text-slate-900">快速打印</h3>
            <p className="text-xs text-slate-500">
              目标: [{printer.hostName}] {printer.name}
            </p>
          </div>
          <button onClick={onClose} className="rounded-lg p-1 text-slate-400 hover:bg-slate-100">
            <X className="h-5 w-5" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="mt-4 space-y-4">
          <label className="flex cursor-pointer flex-col items-center justify-center rounded-xl border-2 border-dashed border-slate-200 bg-slate-50/70 px-4 py-6 text-center hover:border-indigo-400">
            <FileUp className="mb-2 h-7 w-7 text-indigo-500" />
            <span className="text-sm font-medium text-slate-700">
              {file ? file.name : '点击选择 PDF / 图片 / TXT 文件'}
            </span>
            <span className="mt-1 text-xs text-slate-400">
              {file ? `${(file.size / 1024).toFixed(1)} KB` : '支持 PDF、PNG、JPG、TXT，零驱动直打'}
            </span>
            <input
              type="file"
              accept=".pdf,.png,.jpg,.jpeg,.gif,.bmp,.txt,application/pdf,image/*,text/plain"
              className="hidden"
              onChange={(e) => setFile(e.target.files?.[0] ?? null)}
            />
          </label>

          <div className="grid grid-cols-3 gap-3">
            <div>
              <label className="block text-xs font-medium text-slate-700">份数</label>
              <input
                type="number"
                min={1}
                max={99}
                value={copies}
                onChange={(e) => setCopies(Math.max(1, Number(e.target.value) || 1))}
                className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-1.5 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-700">色彩</label>
              <select
                value={colorMode}
                onChange={(e) => setColorMode(e.target.value as 'color' | 'monochrome')}
                className="mt-1 w-full rounded-xl border border-slate-200 px-2.5 py-1.5 text-sm"
              >
                <option value="color">彩色</option>
                <option value="monochrome">黑白</option>
              </select>
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-700">双面</label>
              <select
                value={duplex}
                onChange={(e) => setDuplex(e.target.value as PrintOptions['duplex'])}
                className="mt-1 w-full rounded-xl border border-slate-200 px-2.5 py-1.5 text-sm"
              >
                <option value="one-sided">单面</option>
                <option value="two-sided-long-edge">长边翻页</option>
                <option value="two-sided-short-edge">短边翻页</option>
              </select>
            </div>
          </div>

          {err && <div className="rounded-lg bg-rose-50 px-3 py-2 text-xs text-rose-700">{err}</div>}

          <div className="flex justify-end gap-2 pt-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={!file || loading}
              className="rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-700 disabled:opacity-50"
            >
              {loading ? '正在发送打印…' : '立即打印'}
            </button>
          </div>
        </form>
      </div>
    </div>
  )
}

interface ManualPrinterModalProps {
  onClose: () => void
  onSubmit: (name: string, host: string, port: number, protocol: string, resourcePath: string) => Promise<void>
}

export const ManualPrinterModal: React.FC<ManualPrinterModalProps> = ({ onClose, onSubmit }) => {
  const [name, setName] = useState('')
  const [host, setHost] = useState('')
  const [port, setPort] = useState(631)
  const [protocol, setProtocol] = useState('ipp')
  const [resourcePath, setResourcePath] = useState('/ipp/print')
  const [loading, setLoading] = useState(false)
  const [err, setErr] = useState('')

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setErr('')
    setLoading(true)
    try {
      await onSubmit(name, host, port, protocol, resourcePath)
      onClose()
    } catch (error) {
      setErr(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4 backdrop-blur-sm">
      <div className="w-full max-w-md rounded-2xl bg-white p-6 shadow-xl">
        <div className="flex items-center justify-between">
          <h3 className="text-lg font-semibold text-slate-900">手动添加局域网打印机</h3>
          <button onClick={onClose} className="rounded-lg p-1 text-slate-400 hover:bg-slate-100">
            <X className="h-5 w-5" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="mt-4 space-y-4">
          <div>
            <label className="block text-xs font-medium text-slate-700">打印机名称</label>
            <input
              type="text"
              required
              placeholder="例如：办公室 HP LaserJet"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2 text-sm"
            />
          </div>

          <div className="grid grid-cols-3 gap-3">
            <div className="col-span-2">
              <label className="block text-xs font-medium text-slate-700">IP 地址 / 主机名</label>
              <input
                type="text"
                required
                placeholder="192.168.1.50"
                value={host}
                onChange={(e) => setHost(e.target.value)}
                className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-700">端口</label>
              <input
                type="number"
                required
                value={port}
                onChange={(e) => setPort(Number(e.target.value) || 631)}
                className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2 text-sm"
              />
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-medium text-slate-700">协议</label>
              <select
                value={protocol}
                onChange={(e) => {
                  const v = e.target.value
                  setProtocol(v)
                  setPort(v === 'raw' ? 9100 : 631)
                }}
                className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2 text-sm"
              >
                <option value="ipp">IPP (631)</option>
                <option value="raw">RAW Socket (9100)</option>
              </select>
            </div>
            {protocol === 'ipp' && (
              <div>
                <label className="block text-xs font-medium text-slate-700">IPP 路径</label>
                <input
                  type="text"
                  value={resourcePath}
                  onChange={(e) => setResourcePath(e.target.value)}
                  className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2 text-sm"
                />
              </div>
            )}
          </div>

          {err && <div className="rounded-lg bg-rose-50 px-3 py-2 text-xs text-rose-700">{err}</div>}

          <div className="flex justify-end gap-2 pt-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={loading}
              className="rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-700 disabled:opacity-50"
            >
              {loading ? '添加中…' : '保存添加'}
            </button>
          </div>
        </form>
      </div>
    </div>
  )
}

interface InstallLocalPrinterModalProps {
  printer: RemotePrinterView
  onClose: () => void
  onSubmit: (req: LocalInstallRequest) => Promise<void>
}

function defaultLocalPrinterName(printer: RemotePrinterView): string {
  const raw = printer.name || 'Printailcat Printer'
  const parts = raw.split('\\').filter(Boolean)
  const base = parts.length > 0 ? parts[parts.length - 1] : raw
  return `${base.replace(/[,/!]/g, ' ').trim()} (${printer.hostName || 'Printailcat'})`
}

export const InstallLocalPrinterModal: React.FC<InstallLocalPrinterModalProps> = ({
  printer,
  onClose,
  onSubmit,
}) => {
  const canRaw = Boolean(printer.localRawPort && printer.localRawPort > 0)
  const canIPP = printer.protocol !== 'raw' && printer.localPort > 0

  const [mode, setMode] = useState<'pdf' | 'raw' | 'ipp'>(canRaw ? 'pdf' : 'ipp')
  const [printerName, setPrinterName] = useState(defaultLocalPrinterName(printer))
  const [driverList, setDriverList] = useState<LocalDriverList | null>(null)
  const [driverSearch, setDriverSearch] = useState('')
  const [driverName, setDriverName] = useState('')
  const [infPath, setInfPath] = useState('')
  const [setDefault, setSetDefault] = useState(false)
  const [loadingDrivers, setLoadingDrivers] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [err, setErr] = useState('')

  const loadDrivers = async (initial = false) => {
    setLoadingDrivers(true)
    try {
      const list = await api.listLocalDrivers(printer.driver || '')
      setDriverList(list)
      if (initial) {
        if (list.os === 'windows') {
          if (list.matchedVendorDriver && canRaw) {
            setMode('raw')
            setDriverName(list.matchedVendorDriver)
          } else if (list.hasMicrosoftPdf && canRaw) {
            setMode('pdf')
            setDriverName(list.microsoftPdfDriver || 'Microsoft Print To PDF')
          } else if (canRaw) {
            setMode('raw')
            setDriverName('')
          } else {
            setMode('ipp')
            setDriverName('Microsoft IPP Class Driver')
          }
        } else {
          setMode(canIPP ? 'ipp' : 'raw')
          setDriverName(canIPP ? 'everywhere' : 'raw')
        }
      }
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e))
    } finally {
      setLoadingDrivers(false)
    }
  }

  useEffect(() => {
    void loadDrivers(true)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const filteredDrivers = useMemo(() => {
    const all = driverList?.drivers ?? []
    const q = driverSearch.trim().toLowerCase()
    if (!q) return all
    return all.filter((d) => d.toLowerCase().includes(q))
  }, [driverList, driverSearch])

  const handleModeChange = (next: 'pdf' | 'raw' | 'ipp') => {
    setMode(next)
    setErr('')
    if (next === 'pdf') {
      setDriverName(driverList?.microsoftPdfDriver || 'Microsoft Print To PDF')
    } else if (next === 'ipp') {
      if (driverList?.os && driverList.os !== 'windows') {
        setDriverName('everywhere')
      } else {
        setDriverName('Microsoft IPP Class Driver')
      }
    } else {
      setDriverName(driverList?.matchedVendorDriver || '')
    }
  }

  const handleOpenWizard = async () => {
    setErr('')
    try {
      await api.openAddDriverWizard()
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e))
    }
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setErr('')
    setSubmitting(true)
    try {
      await onSubmit({
        hostId: printer.hostId,
        printerId: printer.id,
        printerName: printerName.trim(),
        mode,
        driverName: driverName.trim(),
        infPath: mode === 'raw' ? infPath.trim() || undefined : undefined,
        localPort: printer.localPort,
        localRawPort: printer.localRawPort,
        resourcePath: printer.resourcePath,
        setDefault,
      })
      onClose()
    } catch (error) {
      setErr(error instanceof Error ? error.message : String(error))
    } finally {
      setSubmitting(false)
    }
  }

  const isWindows = driverList?.os === 'windows' || !driverList

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4 backdrop-blur-sm">
      <div className="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl bg-white p-6 shadow-xl">
        <div className="flex items-center justify-between">
          <div>
            <h3 className="flex items-center gap-2 text-lg font-semibold text-slate-900">
              <HardDriveDownload className="h-5 w-5 text-indigo-600" />
              添加到本机系统打印机
            </h3>
            <p className="text-xs text-slate-500">
              将 [{printer.hostName}] {printer.name} 添加到本机「设备和打印机」，支持 Word / WPS / Chrome 直接调用打印
            </p>
          </div>
          <button onClick={onClose} className="rounded-lg p-1 text-slate-400 hover:bg-slate-100">
            <X className="h-5 w-5" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="mt-4 space-y-4">
          <div>
            <label className="block text-xs font-medium text-slate-700">本机显示名称</label>
            <input
              type="text"
              required
              value={printerName}
              onChange={(e) => setPrinterName(e.target.value)}
              className="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-100"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-700">连接与驱动模式</label>
            <div className={`mt-1.5 grid gap-2 ${isWindows ? 'grid-cols-3' : 'grid-cols-2'}`}>
              {isWindows && (
                <button
                  type="button"
                  disabled={!canRaw || (driverList !== null && !driverList.hasMicrosoftPdf)}
                  onClick={() => handleModeChange('pdf')}
                  className={`rounded-xl border p-2.5 text-left transition ${
                    mode === 'pdf'
                      ? 'border-indigo-500 bg-indigo-50/70 ring-1 ring-indigo-500'
                      : 'border-slate-200 hover:bg-slate-50'
                  } disabled:opacity-40`}
                >
                  <div className="text-xs font-semibold text-slate-900">免驱通用 (推荐)</div>
                  <div className="mt-0.5 text-[11px] text-slate-500">
                    内置 PDF 通道，无需原厂驱动，绝不乱码 (Win10/11)
                  </div>
                </button>
              )}
              <button
                type="button"
                disabled={!canRaw}
                onClick={() => handleModeChange('raw')}
                className={`rounded-xl border p-2.5 text-left transition ${
                  mode === 'raw'
                    ? 'border-indigo-500 bg-indigo-50/70 ring-1 ring-indigo-500'
                    : 'border-slate-200 hover:bg-slate-50'
                } disabled:opacity-40`}
              >
                <div className="text-xs font-semibold text-slate-900">原厂驱动 (RAW)</div>
                <div className="mt-0.5 text-[11px] text-slate-500">
                  绑定本机对应型号原厂驱动 (支持 Win7–11)
                </div>
              </button>
              <button
                type="button"
                disabled={!canIPP}
                onClick={() => handleModeChange('ipp')}
                className={`rounded-xl border p-2.5 text-left transition ${
                  mode === 'ipp'
                    ? 'border-indigo-500 bg-indigo-50/70 ring-1 ring-indigo-500'
                    : 'border-slate-200 hover:bg-slate-50'
                } disabled:opacity-40`}
              >
                <div className="text-xs font-semibold text-slate-900">系统 IPP 模式</div>
                <div className="mt-0.5 text-[11px] text-slate-500">
                  IPP 通用队列 (macOS / Linux / Win10+)
                </div>
              </button>
            </div>
          </div>

          {driverList && driverList.matchedVendorDriver ? (
            <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs text-emerald-800">
              已在本机检测到与主机匹配的原厂驱动：<strong>{driverList.matchedVendorDriver}</strong>
            </div>
          ) : driverList && mode === 'pdf' ? (
            <div className="rounded-xl border border-indigo-200 bg-indigo-50 px-3 py-2 text-xs text-indigo-800">
              未在本机检测到主机原厂驱动（{printer.driver || '未知型号'}），已自动选择「<strong>免驱通用模式 (PDF 通道)</strong>」，无需安装任何驱动即可清晰输出、避免乱码。
            </div>
          ) : driverList && mode === 'raw' && !driverList.matchedVendorDriver ? (
            <div className="rounded-xl border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-800">
              注意：未在本机检测到「{printer.driver || '远端型号'}」原厂驱动。请不要选择 Microsoft IPP / XPS / 通用驱动（直接 RAW 输出会打印乱码），请通过下方 INF 或 Windows 向导安装原厂驱动，或改用免驱模式。
            </div>
          ) : null}

          {mode === 'pdf' ? (
            <div className="space-y-1.5 rounded-xl border border-slate-200 bg-slate-50/60 p-3.5 text-xs text-slate-600">
              <div className="font-medium text-slate-800">零驱动 PDF 打印通道说明</div>
              <p>
                将系统内置 <code className="rounded bg-white px-1 py-0.5">Microsoft Print To PDF</code> 绑定到固定通道{' '}
                <code className="rounded bg-white px-1 py-0.5">{printer.localRawAddr}</code>。所有文档以矢量 PDF
                静默传输到主机端并高清渲染输出，不会弹出保存对话框。
              </p>
            </div>
          ) : (
            <div className="space-y-2 rounded-xl border border-slate-200 bg-slate-50/60 p-3.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-xs font-medium text-slate-700">
                  选择或指定打印机驱动
                  {printer.driver ? (
                    <span className="ml-1.5 font-normal text-indigo-600">(主机端：{printer.driver})</span>
                  ) : null}
                </span>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => void loadDrivers(false)}
                    className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-50"
                  >
                    <RefreshCw className={`h-3 w-3 ${loadingDrivers ? 'animate-spin' : ''}`} />
                    刷新驱动
                  </button>
                  {driverList?.supportsNativeWizard && (
                    <button
                      type="button"
                      onClick={() => void handleOpenWizard()}
                      className="inline-flex items-center gap-1 rounded-lg border border-indigo-200 bg-white px-2 py-1 text-[11px] font-medium text-indigo-700 hover:bg-indigo-50"
                    >
                      <Wrench className="h-3 w-3" />
                      Windows 安装向导
                    </button>
                  )}
                </div>
              </div>

              {filteredDrivers.length > 0 || driverSearch ? (
                <>
                  <input
                    type="text"
                    placeholder="搜索本机已安装驱动（例如 EPSON / Canon / HP）…"
                    value={driverSearch}
                    onChange={(e) => setDriverSearch(e.target.value)}
                    className="w-full rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs"
                  />
                  <select
                    value={driverList?.drivers.includes(driverName) ? driverName : ''}
                    onChange={(e) => {
                      if (e.target.value) setDriverName(e.target.value)
                    }}
                    className="w-full rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs"
                  >
                    <option value="">-- 从本机已安装驱动中选择 ({filteredDrivers.length}) --</option>
                    {filteredDrivers.map((d) => (
                      <option key={d} value={d}>
                        {d}
                      </option>
                    ))}
                  </select>
                </>
              ) : null}

              <div>
                <label className="block text-[11px] text-slate-500">
                  当前驱动名称（必须与本机系统或 INF 中的型号名称一致）
                </label>
                <input
                  type="text"
                  required
                  placeholder={mode === 'raw' ? '请输入与主机一致的原厂驱动名，如 EPSON L6260 Series' : 'Microsoft IPP Class Driver'}
                  value={driverName}
                  onChange={(e) => setDriverName(e.target.value)}
                  className="mt-1 w-full rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs"
                />
              </div>

              {mode === 'raw' && isWindows && (
                <div>
                  <label className="block text-[11px] text-slate-500">
                    可选：原厂驱动 INF 文件完整路径（若本机尚未安装原厂驱动，可填入解压目录里的 .inf 自动安装）
                  </label>
                  <input
                    type="text"
                    placeholder="例如：D:\Drivers\EPSON\E_WF21NE.INF（留空则直接使用上面选中的已安装驱动）"
                    value={infPath}
                    onChange={(e) => setInfPath(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 font-mono text-[11px]"
                  />
                </div>
              )}
            </div>
          )}

          <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-700">
            <input
              type="checkbox"
              checked={setDefault}
              onChange={(e) => setSetDefault(e.target.checked)}
              className="h-4 w-4 rounded accent-indigo-600"
            />
            添加后设为系统默认打印机
          </label>

          {isWindows && (
            <div className="rounded-lg bg-amber-50 px-3 py-2 text-[11px] text-amber-800">
              提示：添加系统端口和打印机时，Windows 会弹出一次管理员权限确认（UAC），请点击「是」。之后重启软件端口也不会变化。
            </div>
          )}

          {err && <div className="rounded-lg bg-rose-50 px-3 py-2 text-xs text-rose-700">{err}</div>}

          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={onClose}
              className="rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={submitting}
              className="rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-700 disabled:opacity-50"
            >
              {submitting ? '正在添加到本机…' : '确认添加并安装'}
            </button>
          </div>
        </form>
      </div>
    </div>
  )
}
