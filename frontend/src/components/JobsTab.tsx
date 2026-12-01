import React from 'react'
import { ArrowDownLeft, ArrowUpRight, FileText } from 'lucide-react'
import { PrintJob } from '../types'
import { formatBytes, formatTime } from '../utils/format'

interface Props {
  jobs: PrintJob[]
}

export const JobsTab: React.FC<Props> = ({ jobs }) => {
  return (
    <div className="space-y-5">
      <div>
        <h2 className="text-xl font-semibold text-slate-900">打印任务记录</h2>
        <p className="text-sm text-slate-500">实时追踪本机接收的远端打印任务与本机发起的快速打印任务。</p>
      </div>

      {jobs.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 bg-white p-12 text-center">
          <FileText className="mx-auto mb-3 h-10 w-10 text-slate-300" />
          <p className="text-sm text-slate-500">暂无打印任务记录。</p>
        </div>
      ) : (
        <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
          <div className="overflow-x-auto">
            <table className="min-w-full divide-y divide-slate-100 text-left text-sm">
              <thead className="bg-slate-50 text-xs font-medium text-slate-500">
                <tr>
                  <th className="px-4 py-3">方向</th>
                  <th className="px-4 py-3">任务名称</th>
                  <th className="px-4 py-3">打印机</th>
                  <th className="px-4 py-3">来源 / 目标</th>
                  <th className="px-4 py-3">格式与大小</th>
                  <th className="px-4 py-3">状态</th>
                  <th className="px-4 py-3">时间</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {jobs.map((job) => (
                  <tr key={job.id} className="hover:bg-slate-50/70">
                    <td className="px-4 py-3">
                      {job.direction === 'incoming' ? (
                        <span className="inline-flex items-center gap-1 rounded-md bg-sky-50 px-2 py-0.5 text-xs font-medium text-sky-700">
                          <ArrowDownLeft className="h-3 w-3" /> 接收
                        </span>
                      ) : (
                        <span className="inline-flex items-center gap-1 rounded-md bg-indigo-50 px-2 py-0.5 text-xs font-medium text-indigo-700">
                          <ArrowUpRight className="h-3 w-3" /> 发送
                        </span>
                      )}
                    </td>
                    <td className="px-4 py-3 font-medium text-slate-900">
                      <div>{job.jobName}</div>
                      {job.error && <div className="mt-0.5 text-xs text-rose-600">{job.error}</div>}
                    </td>
                    <td className="px-4 py-3 text-slate-700">{job.printerName}</td>
                    <td className="px-4 py-3 text-slate-500">{job.source}</td>
                    <td className="px-4 py-3 text-xs text-slate-500">
                      {job.format} · {formatBytes(job.sizeBytes)}
                      {job.pages > 0 ? ` · ${job.pages}页` : ''}
                    </td>
                    <td className="px-4 py-3">
                      <span
                        className={`inline-flex rounded-full px-2 py-0.5 text-xs font-medium ${
                          job.status === 'completed'
                            ? 'bg-emerald-50 text-emerald-700'
                            : job.status === 'failed'
                              ? 'bg-rose-50 text-rose-700'
                              : 'bg-amber-50 text-amber-700'
                        }`}
                      >
                        {job.status}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-xs text-slate-400">{formatTime(job.createdAt)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  )
}
