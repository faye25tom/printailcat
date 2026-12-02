import React from 'react'
import {
  Copy,
  FileCheck2,
  HardDriveDownload,
  Link2,
  Plus,
  Printer,
  RefreshCw,
  Send,
  SlidersHorizontal,
  Trash2,
  Wifi,
  WifiOff,
  CheckCircle2,
} from 'lucide-react'
import { RemoteHostView, RemotePrinterView } from '../types'
import { kindLabel } from '../utils/format'

interface Props {
  hosts: RemoteHostView[]
  onOpenPairModal: () => void
  onOpenQuickPrint: (printer: RemotePrinterView) => void
  onOpenInstallLocal: (printer: RemotePrinterView) => void
  onPrintTestPage: (printerName: string) => void
  onOpenPrinterProperties: (printerName: string) => void
  onUninstallLocal: (printerName: string, portName: string) => void
  onRemoveHost: (hostId: string, name: string) => void
  onRefresh: () => void
  onCopy: (text: string, label: string) => void
}

export const RemotePrintersTab: React.FC<Props> = ({
  hosts,
  onOpenPairModal,
  onOpenQuickPrint,
  onOpenInstallLocal,
  onPrintTestPage,
  onOpenPrinterProperties,
  onUninstallLocal,
  onRemoveHost,
  onRefresh,
  onCopy,
}) => {
  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold text-slate-900">远端打印机</h2>
          <p className="text-sm text-slate-500">
            通过 P2P 加密隧道连接的异地主机与共享打印机，已通过本机 mDNS 自动暴露给系统打印对话框。
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button
            onClick={onRefresh}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
          >
            <RefreshCw className="h-4 w-4" />
            刷新状态
          </button>
          <button
            onClick={onOpenPairModal}
            className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-3.5 py-2 text-sm font-medium text-white shadow-sm hover:bg-indigo-700"
          >
            <Plus className="h-4 w-4" />
            配对新主机
          </button>
        </div>
      </div>

      {hosts.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 bg-white p-12 text-center">
          <div className="mx-auto mb-3 flex h-12 w-12 items-center justify-center rounded-xl bg-indigo-50 text-indigo-600">
            <Link2 className="h-6 w-6" />
          </div>
          <h3 className="text-base font-medium text-slate-900">暂未连接任何远端打印主机</h3>
          <p className="mx-auto mt-1 max-w-md text-sm text-slate-500">
            在打印机所在电脑打开「本机共享 → 生成配对码」，然后点击右上角「配对新主机」粘贴邀请链接或地址即可建立 P2P 直连。
          </p>
          <button
            onClick={onOpenPairModal}
            className="mt-5 inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-700"
          >
            <Plus className="h-4 w-4" />
            立即配对主机
          </button>
        </div>
      ) : (
        <div className="space-y-5">
          {hosts.map((host) => (
            <div key={host.id} className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-100 bg-slate-50/70 px-5 py-3.5">
                <div className="flex items-center gap-3">
                  <span
                    className={`inline-flex h-2.5 w-2.5 rounded-full ${
                      host.status === 'connected'
                        ? 'bg-emerald-500'
                        : host.status === 'connecting'
                          ? 'bg-amber-400 animate-pulse'
                          : 'bg-rose-500'
                    }`}
                  />
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="font-semibold text-slate-900">{host.name}</span>
                      <span
                        className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium ${
                          host.status === 'connected'
                            ? 'bg-emerald-50 text-emerald-700'
                            : host.status === 'connecting'
                              ? 'bg-amber-50 text-amber-700'
                              : 'bg-rose-50 text-rose-700'
                        }`}
                      >
                        {host.status === 'connected' ? (
                          <>
                            <Wifi className="h-3 w-3" />
                            在线 {host.latencyMs > 0 ? `(${host.latencyMs}ms)` : ''}
                          </>
                        ) : host.status === 'connecting' ? (
                          '连接中…'
                        ) : (
                          <>
                            <WifiOff className="h-3 w-3" />
                            离线
                          </>
                        )}
                      </span>
                    </div>
                    <p className="mt-0.5 font-mono text-xs text-slate-400">
                      {host.tailcatAddr.slice(0, 28)}…
                      {host.lastError && host.status !== 'connected' ? ` · ${host.lastError}` : ''}
                    </p>
                  </div>
                </div>
                <button
                  onClick={() => onRemoveHost(host.id, host.name)}
                  className="inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 text-xs font-medium text-rose-600 hover:bg-rose-50"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                  移除主机
                </button>
              </div>

              {host.printers.length === 0 ? (
                <div className="px-5 py-6 text-sm text-slate-500">
                  {host.status === 'connected' ? '该主机当前没有开启共享的打印机。' : '等待隧道握手完成后同步打印机列表…'}
                </div>
              ) : (
                <div className="grid gap-4 p-5 sm:grid-cols-2">
                  {host.printers.map((p) => (
                    <div
                      key={p.id}
                      className="flex flex-col justify-between rounded-xl border border-slate-200 p-4 transition hover:border-indigo-200 hover:shadow-sm"
                    >
                      <div>
                        <div className="flex items-start justify-between gap-2">
                          <div className="flex items-center gap-2.5">
                            <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-indigo-50 text-indigo-600">
                              <Printer className="h-5 w-5" />
                            </div>
                            <div>
                              <h4 className="font-medium text-slate-900">{p.name}</h4>
                              <p className="text-xs text-slate-500">
                                {kindLabel(p.kind)}
                                {p.driver ? ` · ${p.driver}` : ''}
                              </p>
                            </div>
                          </div>
                          <span className="rounded-full bg-slate-100 px-2 py-0.5 text-xs font-medium text-slate-600">
                            {p.protocol.toUpperCase()}
                          </span>
                        </div>

                        <div className="mt-3 flex flex-wrap items-center gap-2 text-xs text-slate-500">
                          {p.installedLocalName && (
                            <span className="inline-flex items-center gap-1 rounded-md bg-indigo-50 px-2 py-0.5 font-medium text-indigo-700">
                              <FileCheck2 className="h-3 w-3" />
                              已添加到本机：{p.installedLocalName}
                            </span>
                          )}
                          {p.mdnsPublished && (
                            <span className="inline-flex items-center gap-1 rounded-md bg-emerald-50 px-2 py-0.5 text-emerald-700">
                              <CheckCircle2 className="h-3 w-3" />
                              系统免驱可发现
                            </span>
                          )}
                          {p.colorSupported && (
                            <span className="rounded-md bg-slate-100 px-2 py-0.5">彩色</span>
                          )}
                          {p.duplexSupported && (
                            <span className="rounded-md bg-slate-100 px-2 py-0.5">双面</span>
                          )}
                        </div>

                        <div className="mt-3 space-y-1.5">
                          <div className="flex items-center justify-between rounded-lg bg-slate-50 px-2.5 py-1.5 text-xs">
                            <code className="truncate text-slate-600">{p.localUrl}</code>
                            <button
                              onClick={() => onCopy(p.localUrl, '打印机 IPP 地址')}
                              className="ml-2 shrink-0 text-slate-400 hover:text-indigo-600"
                              title="复制本地代理地址"
                            >
                              <Copy className="h-3.5 w-3.5" />
                            </button>
                          </div>
                          {p.localRawAddr && p.protocol !== 'raw' && (
                            <div className="flex items-center justify-between rounded-lg bg-slate-50 px-2.5 py-1 text-[11px]">
                              <span className="truncate text-slate-500">
                                RAW 驱动端口：<code className="text-slate-700">{p.localRawAddr}</code>
                              </span>
                              <button
                                onClick={() => onCopy(p.localRawAddr || '', 'RAW 端口地址')}
                                className="ml-2 shrink-0 text-slate-400 hover:text-indigo-600"
                                title="复制 RAW 端口地址"
                              >
                                <Copy className="h-3 w-3" />
                              </button>
                            </div>
                          )}
                        </div>
                      </div>

                      <div className="mt-4 flex flex-wrap items-center justify-end gap-2">
                        {p.installedLocalName ? (
                          <>
                            <button
                              onClick={() => onOpenInstallLocal(p)}
                              className="inline-flex items-center gap-1 rounded-lg border border-indigo-200 bg-indigo-50 px-2.5 py-1.5 text-xs font-medium text-indigo-700 hover:bg-indigo-100"
                            >
                              <HardDriveDownload className="h-3 w-3" />
                              重新配置
                            </button>
                            <button
                              onClick={() => onPrintTestPage(p.installedLocalName!)}
                              className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
                            >
                              测试页
                            </button>
                            <button
                              onClick={() => onOpenPrinterProperties(p.installedLocalName!)}
                              className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
                            >
                              <SlidersHorizontal className="h-3 w-3" />
                              属性/换驱动
                            </button>
                            <button
                              onClick={() =>
                                onUninstallLocal(p.installedLocalName!, p.installedPortName || '')
                              }
                              className="inline-flex items-center gap-1 rounded-lg border border-rose-200 px-2.5 py-1.5 text-xs font-medium text-rose-600 hover:bg-rose-50"
                            >
                              移除本机
                            </button>
                          </>
                        ) : (
                          <button
                            onClick={() => onOpenInstallLocal(p)}
                            className="inline-flex items-center gap-1.5 rounded-lg border border-indigo-200 bg-indigo-50 px-3 py-1.5 text-xs font-medium text-indigo-700 hover:bg-indigo-100"
                          >
                            <HardDriveDownload className="h-3.5 w-3.5" />
                            添加到本机
                          </button>
                        )}
                        <button
                          onClick={() => onOpenQuickPrint(p)}
                          className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-indigo-700"
                        >
                          <Send className="h-3.5 w-3.5" />
                          快速打印文件
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
