import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Bell, X } from 'lucide-react'
import { request, type BroadcastStatus, type PushAudience, type PushAudienceCounts } from './api'
import { useI18n } from './i18n'

export function BroadcastPush({ onClose, initialAudience = 'all' }: { onClose: () => void; initialAudience?: PushAudience }) {
  const { t, formatNumber } = useI18n()
  const [counts, setCounts] = useState<PushAudienceCounts | null>(null)
  const [loading, setLoading] = useState(true)
  const [audience, setAudience] = useState<PushAudience>(initialAudience)
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  const [job, setJob] = useState<BroadcastStatus | null>(null)
  const requestId = useRef(crypto.randomUUID())
  const labels: Record<PushAudience, string> = { all: t('audienceAll'), business: t('audienceBusiness'), customer: t('audienceCustomer'), inactive: t('audienceInactive') }
  const selected = counts?.[audience]
  const sending = job?.state === 'queued' || job?.state === 'sending'

  useEffect(() => {
    let current = true
    request<PushAudienceCounts>('/push/audiences').then((result) => { if (current) setCounts(result) })
      .catch(() => { if (current) setMessage(t('audienceLoadError')) })
      .finally(() => { if (current) setLoading(false) })
    return () => { current = false }
  }, [t])

  useEffect(() => {
    const id = sessionStorage.getItem('atelyam-last-broadcast')
    if (!id) return
    request<BroadcastStatus>(`/push/broadcast/${id}`).then(setJob).catch(() => sessionStorage.removeItem('atelyam-last-broadcast'))
  }, [])

  useEffect(() => {
    if (!job || (job.state !== 'queued' && job.state !== 'sending')) return
    const timer = window.setInterval(() => {
      request<BroadcastStatus>(`/push/broadcast/${job.requestId}`).then(setJob).catch(() => {})
    }, 2000)
    return () => window.clearInterval(timer)
  }, [job?.requestId, job?.state])

  function invalidate() { setConfirm(false); requestId.current = crypto.randomUUID() }

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!selected || selected.devices < 1 || sending) return
    if (!confirm) { setConfirm(true); return }
    setBusy(true)
    setMessage('')
    try {
      const result = await request<BroadcastStatus>('/push/broadcast', {
        method: 'POST', body: JSON.stringify({ requestId: requestId.current, audience, title, body, expectedDeviceCount: selected.devices }),
      })
      setJob(result)
      sessionStorage.setItem('atelyam-last-broadcast', result.requestId)
      setTitle(''); setBody(''); invalidate()
      setCounts(await request<PushAudienceCounts>('/push/audiences'))
    } catch (error) {
      setMessage(error instanceof Error ? error.message : t('pushError'))
      setConfirm(false)
    } finally { setBusy(false) }
  }

  return <div className="drawer-layer" role="presentation" onMouseDown={(event) => { if (!busy && event.target === event.currentTarget) onClose() }}>
    <aside className="detail-drawer" role="dialog" aria-modal="true" aria-label={t('broadcastPush')}>
      <div className="drawer-top"><span>{t('broadcastPush')}</span><button className="icon-button" onClick={onClose} disabled={busy} aria-label={t('close')}><X size={22} /></button></div>
      <div className="drawer-content"><form className="push-form broadcast-form" onSubmit={submit}>
        <h3><Bell size={18} /> {t('broadcastPush')}</h3>
        <label htmlFor="broadcast-audience">{t('audience')}</label>
        <select id="broadcast-audience" value={audience} disabled={busy || loading || sending} onChange={(event) => { setAudience(event.target.value as PushAudience); invalidate() }}>
          {(['all', 'business', 'customer', 'inactive'] as PushAudience[]).map((value) => <option key={value} value={value}>{labels[value]}</option>)}
        </select>
        {selected ? <div className="audience-metrics" role="status">
          <div><span>{t('pushAccounts')}</span><strong>{formatNumber(selected.accounts)}</strong></div>
          <div><span>{t('pushReachable')}</span><strong>{formatNumber(selected.reachableUsers)}</strong></div>
          <div><span>{t('pushDevices')}</span><strong>{formatNumber(selected.devices)}</strong></div>
        </div> : <p className="push-note" role="status">{loading ? t('loading') : t('audienceLoadError')}</p>}
        {selected && audience === 'all' && selected.unlinkedDevices > 0 && <p className="audience-hint">{t('pushLegacy', { count: formatNumber(selected.unlinkedDevices) })}</p>}
        {selected && audience !== 'all' && selected.accounts > selected.reachableUsers && <p className="audience-hint">{t('pushUnavailable', { count: formatNumber(selected.accounts - selected.reachableUsers) })}</p>}
        {selected && audience === 'inactive' && selected.unlinkedDevices > 0 && <p className="audience-hint">{t('pushInactiveLegacy', { count: formatNumber(selected.unlinkedDevices) })}</p>}
        <label htmlFor="broadcast-title">{t('pushTitle')}</label>
        <input id="broadcast-title" value={title} maxLength={100} required disabled={busy || sending} onChange={(event) => { setTitle(event.target.value); invalidate() }} />
        <label htmlFor="broadcast-body">{t('pushBody')}</label>
        <textarea id="broadcast-body" value={body} maxLength={500} required rows={4} disabled={busy || sending} onChange={(event) => { setBody(event.target.value); invalidate() }} />
        {confirm && <p className="push-confirm">{t('broadcastConfirm', { audience: labels[audience], devices: formatNumber(selected?.devices ?? 0) })}</p>}
        {job && <p className="push-message" role="status">{t(sending ? 'broadcastProgress' : 'broadcastResult', { sent: formatNumber(job.sent), total: formatNumber(job.total), failed: formatNumber(job.failed), unknown: formatNumber(job.unknown) })}</p>}
        {message && <p className="push-message" role="status">{message}</p>}
        <button className="primary-button" type="submit" disabled={busy || sending || !selected || selected.devices < 1}>{t(busy ? 'saving' : confirm ? 'sendNow' : 'preparePush')}</button>
      </form></div>
    </aside>
  </div>
}
