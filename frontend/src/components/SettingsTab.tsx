import React, { useEffect, useState } from 'react'
import { Save } from 'lucide-react'
import { AppState } from '../types'

interface Props {
  state: AppState
  onSave: (deviceName: string, lanBroadcast: boolean) => Promise<void>
}

export const SettingsTab: React.FC<Props> = ({ state, onSave }) => {
  const [deviceName, setDeviceName] = useState(state.deviceName)
  const [lanBroadcast, setLanBroadcast] = useState(state.lanBroadcast)
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    setDeviceName(state.deviceName)
    setLanBroadcast(state.lanBroadcast)
  }, [state.deviceName, state.lanBroadcast])

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      await onSave(deviceName, lanBroadcast)
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="max-w-2xl space-y-6">
      <div>
        <h2 className="text-xl font-semibold text-slate-900">系统设置</h2>
        <p className="text-sm text-slate-500">管理本机标识名称、局域网重广播与跨端运行信息。</p>
      </div>

      <form onSubmit={submit} className="space-y-5 rounded-2xl border border-slate-200 bg-white p-6 shadow-sm">
        <div>
          <label className="block text-sm font-medium text-slate-700">设备名称</label>
          <input
            type="text"
            value={deviceName}
            onChange={(e) => setDeviceName(e.target.value)}
            required
            className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2 text-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-100"
          />
          <p className="mt-1 text-xs text-slate-400">配对时向对方主机展示的设备名称。</p>
        </div>

        <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-4">
          <label className="flex cursor-pointer items-start gap-3">
            <input
              type="checkbox"
              checked={lanBroadcast}
              onChange={(e) => setLanBroadcast(e.target.checked)}
              className="mt-1 h-4 w-4 rounded accent-indigo-600"
            />
            <div>
              <div className="text-sm font-medium text-slate-900">
                向本机所在局域网广播远端打印机（支持手机 AirPrint / Mopria）
              </div>
              <p className="mt-0.5 text-xs text-slate-500">
                关闭时仅绑定在 127.0.0.1 供本机使用；开启后将监听 0.0.0.0 并对外通告 mDNS，同一 Wi-Fi 下的手机或平板可直接打印（需系统防火墙放行）。
              </p>
            </div>
          </label>
        </div>

        <div className="flex justify-end">
          <button
            type="submit"
            disabled={saving}
            className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-700 disabled:opacity-50"
          >
            <Save className="h-4 w-4" />
            {saving ? '保存中…' : '保存设置'}
          </button>
        </div>
      </form>

      <div className="rounded-2xl border border-slate-200 bg-white p-5 text-xs text-slate-500 shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span>
            Printailcat v{state.version} · 运行环境: {state.os}/{state.arch}
          </span>
          <span className="font-mono text-slate-400">github.com/faye25tom/printailcat (MIT)</span>
        </div>
      </div>
    </div>
  )
}
