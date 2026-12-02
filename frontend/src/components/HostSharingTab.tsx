import React, { useEffect, useState } from 'react'
import {
  Copy,
  KeyRound,
  Plus,
  Printer,
  QrCode,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  Trash2,
  X,
} from 'lucide-react'
import { AppState } from '../types'
import { formatTime, kindLabel } from '../utils/format'

interface Props {
  state: AppState
  onToggleHost: (enabled: boolean) => void
  onRetryHost: () => void
  onStartPairing: () => void
  onCancelPairing: () => void
  onRevokeClient: (pubKey: string, name: string) => void
  onTogglePrinter: (printerId: string, enabled: boolean) => void
  onOpenManualModal: () => void
  onRemoveManualPrinter: (id: string) => void
  onRefresh: () => void
  onCopy: (text: string, label: string) => void
}

export const HostSharingTab: React.FC<Props> = ({
  state,
  onToggleHost,
  onRetryHost,
  onStartPairing,
  onCancelPairing,
  onRevokeClient,
  onTogglePrinter,
  onOpenManualModal,
  onRemoveManualPrinter,
  onRefresh,
  onCopy,
}) => {
  const [secondsLeft, setSecondsLeft] = useState(0)

  useEffect(() => {
    if (!state.pairing) {
      setSecondsLeft(0)
      return
    }
    const update = () => {
      const diff = Math.max(0, Math.floor((new Date(state.pairing!.expiresAt).getTime() - Date.now()) / 1000))
      setSecondsLeft(diff)
    }
    update()
    const timer = setInterval(update, 1000)
    return () => clearInterval(timer)
  }, [state.pairing])

  const mins = Math.floor(secondsLeft / 60)
  const secs = secondsLeft % 60

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold text-slate-900">本机共享</h2>
          <p className="text-sm text-slate-500">
            将本机 USB、Windows 共享及局域网打印机通过 <code className="rounded bg-slate-100 px-1">tailcat</code> P2P 隧道共享给授权设备。
          </p>
        </div>
        <label className="inline-flex cursor-pointer items-center gap-2.5 rounded-xl border border-slate-200 bg-white px-3.5 py-2 shadow-sm">
          <span className="text-sm font-medium text-slate-700">共享服务</span>
          <input
            type="checkbox"
            checked={state.hostEnabled}
            onChange={(e) => onToggleHost(e.target.checked)}
            className="h-4 w-4 rounded accent-indigo-600"
          />
        </label>
      </div>

      {/* Host status + Pairing card */}
      <div className="grid gap-5 lg:grid-cols-2">
        <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
          <div className="flex items-center justify-between gap-2">
            <h3 className="font-semibold text-slate-900">节点状态与固定地址</h3>
            <div className="flex items-center gap-2">
              {state.hostEnabled && !state.hostStatus.running && (
                <button
                  onClick={onRetryHost}
                  className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50"
                >
                  <RefreshCw className="h-3 w-3" />
                  重试连接
                </button>
              )}
              <span
                className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium ${
                  state.hostStatus.running
                    ? 'bg-emerald-50 text-emerald-700'
                    : 'bg-slate-100 text-slate-600'
                }`}
              >
                <span
                  className={`h-2 w-2 rounded-full ${
                    state.hostStatus.running ? 'bg-emerald-500' : 'bg-slate-400'
                  }`}
                />
                {state.hostStatus.running ? 'P2P 在线等待连接' : state.hostEnabled ? '正在启动隧道…' : '已暂停'}
              </span>
            </div>
          </div>

          <p className="mt-2 text-xs text-slate-500">
            本机私钥已持久化，重启后 Tailcat 地址保持不变。注意：地址包含 WireGuard 预共享密钥，请仅通过下方临时配对码分享给可信设备。
          </p>

          <div className="mt-3 flex items-center justify-between rounded-xl bg-slate-50 px-3 py-2.5">
            <code className="truncate font-mono text-xs text-slate-700">
              {state.hostStatus.tailcatAddr || '尚未就绪'}
            </code>
            {state.hostStatus.tailcatAddr && (
              <button
                onClick={() => onCopy(state.hostStatus.tailcatAddr, 'Tailcat 地址')}
                className="ml-2 shrink-0 rounded-md p-1 text-slate-500 hover:bg-slate-200/70 hover:text-indigo-600"
                title="复制地址"
              >
                <Copy className="h-4 w-4" />
              </button>
            )}
          </div>

          {state.hostStatus.lastError && (
            <div className="mt-3 flex items-start gap-2 rounded-lg bg-rose-50 p-2.5 text-xs text-rose-700">
              <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0" />
              <span>{state.hostStatus.lastError}</span>
            </div>
          )}
        </div>

        <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
          <div className="flex items-center justify-between">
            <h3 className="flex items-center gap-2 font-semibold text-slate-900">
              <KeyRound className="h-4 w-4 text-indigo-600" />
              P2P 安全配对窗口
            </h3>
            {state.pairing && (
              <span className="rounded-full bg-indigo-50 px-2.5 py-0.5 font-mono text-xs font-medium text-indigo-700">
                剩余 {String(mins).padStart(2, '0')}:{String(secs).padStart(2, '0')}
              </span>
            )}
          </div>

          {!state.pairing ? (
            <div className="mt-3 space-y-3">
              <p className="text-xs text-slate-500">
                默认拒绝所有未授权设备。点击下方按钮开启 5 分钟临时配对窗口并生成一次性 6 位 PIN 与邀请链接。
              </p>
              <button
                disabled={!state.hostStatus.running}
                onClick={onStartPairing}
                className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-4 py-2 text-sm font-medium text-white shadow-sm hover:bg-indigo-700 disabled:cursor-not-allowed disabled:opacity-50"
              >
                <QrCode className="h-4 w-4" />
                生成配对码
              </button>
            </div>
          ) : (
            <div className="mt-3 flex flex-col gap-4 sm:flex-row sm:items-center">
              <img
                src={state.pairing.qrCodeData}
                alt="配对二维码"
                className="h-28 w-28 shrink-0 rounded-xl border border-slate-200 bg-white p-1"
              />
              <div className="min-w-0 flex-1 space-y-2">
                <div>
                  <span className="text-xs text-slate-500">一次性配对 PIN</span>
                  <div className="font-mono text-2xl font-bold tracking-[0.2em] text-indigo-600">
                    {state.pairing.pin}
                  </div>
                </div>
                <div className="flex flex-wrap gap-2">
                  <button
                    onClick={() => onCopy(state.pairing!.uri, '邀请链接')}
                    className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100"
                  >
                    <Copy className="h-3.5 w-3.5" />
                    复制完整邀请链接
                  </button>
                  <button
                    onClick={onCancelPairing}
                    className="inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 text-xs font-medium text-rose-600 hover:bg-rose-50"
                  >
                    <X className="h-3.5 w-3.5" />
                    关闭窗口
                  </button>
                </div>
              </div>
            </div>
          )}
        </div>
      </div>

      {/* Local Printers */}
      <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-100 px-5 py-3.5">
          <div>
            <h3 className="font-semibold text-slate-900">可共享的本地与局域网打印机</h3>
            <p className="text-xs text-slate-500">支持 Windows USB / SMB 共享打印机免驱 IPP 桥接与局域网 mDNS 自动发现</p>
          </div>
          <div className="flex items-center gap-2">
            <button
              onClick={onRefresh}
              className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              重新扫描
            </button>
            <button
              onClick={onOpenManualModal}
              className="inline-flex items-center gap-1 rounded-lg bg-slate-900 px-2.5 py-1.5 text-xs font-medium text-white hover:bg-slate-800"
            >
              <Plus className="h-3.5 w-3.5" />
              手动添加网络打印机
            </button>
          </div>
        </div>

        {state.localPrinters.length === 0 ? (
          <div className="px-5 py-8 text-center text-sm text-slate-500">
            未检测到本地或局域网打印机。请检查打印机电源、USB 连接或手动添加网络打印机 IP。
          </div>
        ) : (
          <div className="divide-y divide-slate-100">
            {state.localPrinters.map((p) => (
              <div key={p.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
                <div className="flex items-center gap-3">
                  <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-slate-100 text-slate-600">
                    <Printer className="h-4 w-4" />
                  </div>
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="font-medium text-slate-900">{p.name}</span>
                      {p.isDefault && (
                        <span className="rounded bg-indigo-50 px-1.5 py-0.5 text-[11px] font-medium text-indigo-700">
                          系统默认
                        </span>
                      )}
                      <span className="rounded bg-slate-100 px-1.5 py-0.5 text-[11px] text-slate-600">
                        {kindLabel(p.kind)}
                      </span>
                    </div>
                    <p className="text-xs text-slate-500">
                      状态: {p.status}
                      {p.driver ? ` · 驱动: ${p.driver}` : ''}
                      {p.targetHost ? ` · ${p.targetHost}:${p.targetPort}` : ''}
                    </p>
                  </div>
                </div>

                <div className="flex items-center gap-3">
                  {p.manual && (
                    <button
                      onClick={() => onRemoveManualPrinter(p.id)}
                      className="rounded-lg p-1.5 text-slate-400 hover:bg-rose-50 hover:text-rose-600"
                      title="删除手动打印机"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  )}
                  <label className="inline-flex cursor-pointer items-center gap-2 text-xs font-medium text-slate-700">
                    <span>{p.enabled ? '已共享' : '已屏蔽'}</span>
                    <input
                      type="checkbox"
                      checked={p.enabled}
                      onChange={(e) => onTogglePrinter(p.id, e.target.checked)}
                      className="h-4 w-4 rounded accent-indigo-600"
                    />
                  </label>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Trusted Clients */}
      <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
        <div className="border-b border-slate-100 px-5 py-3.5">
          <h3 className="flex items-center gap-2 font-semibold text-slate-900">
            <ShieldCheck className="h-4 w-4 text-emerald-600" />
            已授权访问设备 ({state.trustedClients.length})
          </h3>
        </div>
        {state.trustedClients.length === 0 ? (
          <div className="px-5 py-6 text-sm text-slate-500">暂无已授权设备。</div>
        ) : (
          <div className="divide-y divide-slate-100">
            {state.trustedClients.map((c) => (
              <div key={c.publicKey} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3">
                <div>
                  <div className="font-medium text-slate-900">{c.name}</div>
                  <div className="mt-0.5 font-mono text-xs text-slate-400">
                    {c.publicKey.slice(0, 26)}… · 配对于 {formatTime(c.pairedAt)}
                  </div>
                </div>
                <button
                  onClick={() => onRevokeClient(c.publicKey, c.name)}
                  className="inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 text-xs font-medium text-rose-600 hover:bg-rose-50"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                  吊销权限
                </button>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
