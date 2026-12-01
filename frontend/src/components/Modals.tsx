import React, { useState } from 'react'
import { FileUp, X } from 'lucide-react'
import { PrintOptions, RemotePrinterView } from '../types'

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
