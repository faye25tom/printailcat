import React, { useCallback, useEffect, useState } from 'react'
import { History, Printer, Settings, Share2 } from 'lucide-react'
import { api } from './api'
import { AppState, PrintOptions, RemotePrinterView } from './types'
import { RemotePrintersTab } from './components/RemotePrintersTab'
import { HostSharingTab } from './components/HostSharingTab'
import { JobsTab } from './components/JobsTab'
import { SettingsTab } from './components/SettingsTab'
import { InstallLocalPrinterModal, ManualPrinterModal, PairHostModal, QuickPrintModal } from './components/Modals'

type Tab = 'remote' | 'host' | 'jobs' | 'settings'

interface ErrorBoundaryState {
  error: string | null
}

class ErrorBoundary extends React.Component<{ children: React.ReactNode }, ErrorBoundaryState> {
  state: ErrorBoundaryState = { error: null }

  static getDerivedStateFromError(err: Error): ErrorBoundaryState {
    return { error: err?.message || String(err) }
  }

  render() {
    if (this.state.error) {
      return (
        <div className="flex h-screen items-center justify-center bg-slate-50 p-6">
          <div className="max-w-md rounded-2xl border border-rose-200 bg-white p-6 shadow-sm">
            <h2 className="text-lg font-semibold text-rose-700">界面渲染异常</h2>
            <p className="mt-2 break-all rounded-lg bg-rose-50 p-3 font-mono text-xs text-rose-800">
              {this.state.error}
            </p>
            <button
              onClick={() => window.location.reload()}
              className="mt-4 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-700"
            >
              重新加载界面
            </button>
          </div>
        </div>
      )
    }
    return this.props.children
  }
}

function AppContent() {
  const [state, setState] = useState<AppState | null>(null)
  const [tab, setTab] = useState<Tab>('remote')
  const [showPairModal, setShowPairModal] = useState(false)
  const [showManualModal, setShowManualModal] = useState(false)
  const [quickPrintTarget, setQuickPrintTarget] = useState<RemotePrinterView | null>(null)
  const [installLocalTarget, setInstallLocalTarget] = useState<RemotePrinterView | null>(null)
  const [toast, setToast] = useState<{ msg: string; err?: boolean } | null>(null)

  const notify = useCallback((msg: string, err = false) => {
    setToast({ msg, err })
    setTimeout(() => {
      setToast((prev) => (prev?.msg === msg ? null : prev))
    }, 3200)
  }, [])

  const loadState = useCallback(async () => {
    try {
      const s = await api.getState()
      setState(s)
    } catch (e) {
      notify(e instanceof Error ? e.message : '无法加载状态', true)
    }
  }, [notify])

  useEffect(() => {
    void loadState()
    const unsub = api.subscribe((pushed) => {
      if (pushed) {
        setState(pushed)
      } else {
        void loadState()
      }
    })
    return () => unsub()
  }, [loadState])

  const handleCopy = async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text)
      notify(`已复制${label}`)
    } catch {
      notify(`复制失败，请手动复制`, true)
    }
  }

  const runAction = async (fn: () => Promise<void>, okMsg?: string) => {
    try {
      await fn()
      await loadState()
      if (okMsg) notify(okMsg)
    } catch (e) {
      notify(e instanceof Error ? e.message : String(e), true)
    }
  }

  if (!state) {
    return (
      <div className="flex h-screen items-center justify-center bg-slate-50 text-sm text-slate-500">
        正在启动 Printailcat 服务…
      </div>
    )
  }

  const navItems: { id: Tab; label: string; icon: typeof Printer; badge?: number }[] = [
    {
      id: 'remote',
      label: '远端打印机',
      icon: Printer,
      badge: state.remoteHosts.reduce((acc, h) => acc + h.printers.length, 0),
    },
    { id: 'host', label: '本机共享', icon: Share2, badge: state.localPrinters.filter((p) => p.enabled).length },
    { id: 'jobs', label: '打印任务', icon: History, badge: state.jobs.length },
    { id: 'settings', label: '系统设置', icon: Settings },
  ]

  return (
    <div className="flex h-screen overflow-hidden bg-slate-50 text-slate-900">
      {/* Sidebar */}
      <aside className="flex w-60 shrink-0 flex-col border-r border-slate-200 bg-white">
        <div className="flex items-center gap-3 border-b border-slate-100 px-5 py-4">
          <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-indigo-600 to-sky-500 text-white shadow-sm">
            <Printer className="h-5 w-5" />
          </div>
          <div>
            <div className="font-bold tracking-tight text-slate-900">Printailcat</div>
            <div className="text-[11px] text-slate-400">Tailcat P2P 跨网打印</div>
          </div>
        </div>

        <nav className="flex-1 space-y-1 p-3">
          {navItems.map((item) => {
            const Icon = item.icon
            const active = tab === item.id
            return (
              <button
                key={item.id}
                onClick={() => setTab(item.id)}
                className={`flex w-full items-center justify-between rounded-xl px-3.5 py-2.5 text-sm font-medium transition ${
                  active
                    ? 'bg-indigo-50 text-indigo-700'
                    : 'text-slate-600 hover:bg-slate-100/70 hover:text-slate-900'
                }`}
              >
                <span className="flex items-center gap-2.5">
                  <Icon className="h-4 w-4" />
                  {item.label}
                </span>
                {item.badge !== undefined && item.badge > 0 && (
                  <span
                    className={`rounded-full px-2 py-0.5 text-xs ${
                      active ? 'bg-indigo-100 text-indigo-700' : 'bg-slate-100 text-slate-500'
                    }`}
                  >
                    {item.badge}
                  </span>
                )}
              </button>
            )
          })}
        </nav>

        <div className="border-t border-slate-100 p-4 text-xs text-slate-500">
          <div className="flex items-center justify-between">
            <span className="truncate font-medium text-slate-700">{state.deviceName}</span>
            <span
              className={`h-2 w-2 shrink-0 rounded-full ${
                state.hostStatus.running ? 'bg-emerald-500' : 'bg-slate-300'
              }`}
              title={state.hostStatus.running ? '本机共享在线' : '本机共享未启动'}
            />
          </div>
          <div className="mt-1 text-[11px] text-slate-400">
            {state.hostStatus.running ? '共享服务在线' : '共享服务已关闭'} · v{state.version}
          </div>
        </div>
      </aside>

      {/* Main content */}
      <main className="flex-1 overflow-y-auto p-6 lg:p-8">
        <div className="mx-auto max-w-5xl">
          {tab === 'remote' && (
            <RemotePrintersTab
              hosts={state.remoteHosts}
              onOpenPairModal={() => setShowPairModal(true)}
              onOpenQuickPrint={(p) => setQuickPrintTarget(p)}
              onOpenInstallLocal={(p) => setInstallLocalTarget(p)}
              onPrintTestPage={(printerName) =>
                void runAction(() => api.printLocalTestPage(printerName), `已向「${printerName}」发送测试页`)
              }
              onOpenPrinterProperties={(printerName) =>
                void runAction(() => api.openLocalPrinterProperties(printerName))
              }
              onUninstallLocal={(printerName, portName) =>
                void runAction(
                  () => api.uninstallLocalPrinter(printerName, portName),
                  `已从本机移除「${printerName}」`,
                )
              }
              onRemoveHost={(id, name) =>
                void runAction(() => api.removeRemoteHost(id), `已移除主机「${name}」`)
              }
              onRefresh={() => void runAction(() => api.refreshPrinters(), '已刷新打印机状态')}
              onCopy={handleCopy}
            />
          )}

          {tab === 'host' && (
            <HostSharingTab
              state={state}
              onToggleHost={(enabled) => void runAction(() => api.setHostEnabled(enabled))}
              onRetryHost={() => void runAction(() => api.retryHost(), '正在重新连接隧道…')}
              onStartPairing={() => void runAction(async () => { await api.startPairing() }, '已开启 5 分钟配对窗口')}
              onCancelPairing={() => void runAction(() => api.cancelPairing(), '已关闭配对窗口')}
              onRevokeClient={(pk, name) =>
                void runAction(() => api.revokeClient(pk), `已吊销设备「${name}」权限`)
              }
              onTogglePrinter={(id, enabled) => void runAction(() => api.setPrinterShared(id, enabled))}
              onOpenManualModal={() => setShowManualModal(true)}
              onRemoveManualPrinter={(id) => void runAction(() => api.removeManualPrinter(id), '已删除打印机')}
              onRefresh={() => void runAction(() => api.refreshPrinters(), '已重新扫描打印机')}
              onCopy={handleCopy}
            />
          )}

          {tab === 'jobs' && <JobsTab jobs={state.jobs} />}

          {tab === 'settings' && (
            <SettingsTab
              state={state}
              onSave={(name, lan) => runAction(() => api.updateSettings(name, lan), '设置已保存')}
            />
          )}
        </div>
      </main>

      {showPairModal && (
        <PairHostModal
          onClose={() => setShowPairModal(false)}
          onSubmit={async (invite, pin, name) => {
            await api.pairRemoteHost(invite, pin, name)
            await loadState()
            notify('P2P 配对成功！已同步远端打印机')
          }}
        />
      )}

      {showManualModal && (
        <ManualPrinterModal
          onClose={() => setShowManualModal(false)}
          onSubmit={async (name, host, port, protocol, resourcePath) => {
            await api.addManualPrinter(name, host, port, protocol, resourcePath)
            await loadState()
            notify('已添加网络打印机')
          }}
        />
      )}

      {quickPrintTarget && (
        <QuickPrintModal
          printer={quickPrintTarget}
          onClose={() => setQuickPrintTarget(null)}
          onSubmit={async (file: File, opts: PrintOptions) => {
            await api.quickPrint(quickPrintTarget.hostId, quickPrintTarget.id, file, opts)
            await loadState()
            notify(`已提交打印任务：${file.name}`)
          }}
        />
      )}

      {installLocalTarget && (
        <InstallLocalPrinterModal
          printer={installLocalTarget}
          onClose={() => setInstallLocalTarget(null)}
          onSubmit={async (req) => {
            const res = await api.installRemotePrinter(req)
            await loadState()
            notify(res.message || `已添加到本机：${res.printerName}`)
          }}
        />
      )}

      {toast && (
        <div
          className={`fixed bottom-5 right-5 z-50 rounded-xl px-4 py-2.5 text-sm font-medium text-white shadow-lg ${
            toast.err ? 'bg-rose-600' : 'bg-slate-900'
          }`}
        >
          {toast.msg}
        </div>
      )}
    </div>
  )
}

export default function App() {
  return (
    <ErrorBoundary>
      <AppContent />
    </ErrorBoundary>
  )
}
