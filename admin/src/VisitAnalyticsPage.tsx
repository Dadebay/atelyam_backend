import { useEffect, useState } from 'react'
import { ArrowDown, ChevronLeft, ChevronRight, Eye, RefreshCw, Search, UserRound, Users } from 'lucide-react'
import { mediaUrl, request, type VisitKind, type VisitReport } from './api'
import { useI18n, type TranslationKey } from './i18n'
import './visit-analytics.css'

const kinds: { kind: VisitKind; label: TranslationKey }[] = [
  { kind: 'business', label: 'businesses' }, { kind: 'product', label: 'products' },
  { kind: 'category', label: 'productCategories' }, { kind: 'business_category', label: 'visitBusinessTypes' },
]

function dateRange(days: number) {
  const parts = new Intl.DateTimeFormat('en', { timeZone: 'Asia/Ashgabat', year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(new Date())
  const part = (name: string) => parts.find((p) => p.type === name)!.value
  const to = `${part('year')}-${part('month')}-${part('day')}`
  const start = new Date(`${to}T12:00:00Z`)
  start.setUTCDate(start.getUTCDate() - days + 1)
  return { from: start.toISOString().slice(0, 10), to }
}

export function VisitAnalyticsPage() {
  const { t, formatNumber, formatDate, formatDateTime } = useI18n()
  const [range, setRange] = useState(() => dateRange(30))
  const [kind, setKind] = useState<VisitKind>('business')
  const [sort, setSort] = useState('visits')
  const [search, setSearch] = useState('')
  const [query, setQuery] = useState('')
  const [page, setPage] = useState(0)
  const [refresh, setRefresh] = useState(0)
  const [report, setReport] = useState<VisitReport | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(false)
  const span = (Date.parse(range.to) - Date.parse(range.from)) / 86400000
  const valid = Number.isFinite(span) && span >= 0 && span < 366

  useEffect(() => {
    const timer = window.setTimeout(() => { setQuery(search.trim()); setPage(0) }, 300)
    return () => window.clearTimeout(timer)
  }, [search])
  useEffect(() => {
    if (!valid) { setLoading(false); return }
    let current = true
    setLoading(true); setError(false)
    const params = new URLSearchParams({ ...range, kind, sort, q: query, offset: String(page * 25) })
    request<VisitReport>(`/analytics/visits?${params}`).then((data) => {
      if (current) setReport(data)
    }).catch(() => { if (current) setError(true) }).finally(() => { if (current) setLoading(false) })
    return () => { current = false }
  }, [range.from, range.to, kind, sort, query, page, refresh, valid])

  const changeRange = (next: typeof range) => { setPage(0); setRange(next) }
  const max = Math.max(1, ...(report?.daily.map((day) => day.visits) ?? []))
  const points = (field: 'visits' | 'visitors') => (report?.daily ?? []).map((day, index, all) => `${28 + index * 844 / Math.max(1, all.length - 1)},${174 - day[field] / max * 145}`).join(' ')
  const cards = [
    { label: 'visitTotal' as const, count: report?.total.visits, icon: Eye },
    { label: 'visitUnique' as const, count: report?.total.visitors, icon: Users },
    { label: 'visitGuests' as const, count: report?.total.guestVisitors, icon: UserRound },
    { label: 'visitAccounts' as const, count: report?.total.users, icon: Users },
  ]
  const hasCurrentReport = report && report.from === range.from && report.to === range.to && report.kind === kind

  return <div className="page visit-page">
    <div className="visit-heading"><div><p className="visit-eyebrow">ATELÝAM · {t('analytics')}</p><h1>{t('visitTitle')}</h1><p>{t('visitIntro')}</p></div>
      <button className="visit-refresh" onClick={() => setRefresh((n) => n + 1)} disabled={loading || !valid}><RefreshCw size={17} className={loading ? 'visit-spinning' : ''} />{t('visitRefresh')}</button>
    </div>
    <div className="visit-filters">
      <div className="visit-presets">{[7, 30, 90].map((days) => <button key={days} onClick={() => changeRange(dateRange(days))}>{t('visitLastDays', { count: days })}</button>)}</div>
      <label>{t('visitFrom')}<input type="date" value={range.from} max={range.to} onChange={(e) => changeRange({ ...range, from: e.target.value })} /></label>
      <label>{t('visitTo')}<input type="date" value={range.to} min={range.from} onChange={(e) => changeRange({ ...range, to: e.target.value })} /></label>
      <small>{t('visitZone')}</small>
    </div>
    {!valid && <p className="banner-error" role="alert">{t('visitInvalidRange')}</p>}
    {error && <p className="banner-error" role="alert">{t('loadError')} <button onClick={() => setRefresh((n) => n + 1)}>{t('visitRefresh')}</button></p>}
    <div className="visit-data" aria-busy={loading}>
      {loading && <div className="visit-loading" role="status">{t('loading')}</div>}
      {valid && hasCurrentReport && <>
        <div className="visit-metrics">{cards.map(({ label, count, icon: Icon }) => <article className="visit-metric" key={label}><span><Icon size={19} />{t(label)}</span><strong>{formatNumber(count ?? 0)}</strong></article>)}</div>
        <section className="visit-chart"><div className="visit-section-heading"><h2>{t('visitDaily')}</h2><div className="visit-legend"><span>{t('visitTotal')}</span><span>{t('visitUnique')}</span></div></div>
          <svg viewBox="0 0 900 200" role="img" aria-label={t('visitDaily')} preserveAspectRatio="none"><title>{t('visitDaily')}</title>
            {[29, 101, 174].map((y) => <line key={y} x1="28" x2="872" y1={y} y2={y} stroke="#e6ece4" />)}
            <polyline points={points('visits')} fill="none" stroke="#205a3d" strokeWidth="3" vectorEffect="non-scaling-stroke" />
            <polyline points={points('visitors')} fill="none" stroke="#85ac79" strokeWidth="2" strokeDasharray="5 4" vectorEffect="non-scaling-stroke" />
            {report.daily.length === 1 && <circle cx="28" cy={174 - report.daily[0].visits / max * 145} r="4" fill="#205a3d" />}
            <text x="28" y="16" fill="#728271" fontSize="12">{formatNumber(max === 1 && report.total.visits === 0 ? 0 : max)}</text>
          </svg>
          <div className="visit-chart-dates"><span>{formatDate(`${report.from}T12:00:00+05:00`)}</span><span>{formatDate(`${report.to}T12:00:00+05:00`)}</span></div>
          <details className="visit-daily-values"><summary>{t('visitDailyValues')}</summary><div><table><thead><tr><th>{t('visitDate')}</th><th>{t('visitTotal')}</th><th>{t('visitUnique')}</th><th>{t('visitAccounts')}</th></tr></thead><tbody>{report.daily.map((day) => <tr key={day.day}><td>{formatDate(`${day.day}T12:00:00+05:00`)}</td><td>{formatNumber(day.visits)}</td><td>{formatNumber(day.visitors)}</td><td>{formatNumber(day.users)}</td></tr>)}</tbody></table></div></details>
        </section>
      </>}
      <section className="visit-ranking">
        <div className="visit-tabs" role="tablist" aria-label={t('visitRanking')}>{kinds.map((tab) => <button key={tab.kind} role="tab" aria-selected={kind === tab.kind} onClick={() => { setKind(tab.kind); setPage(0) }}>{t(tab.label)}</button>)}</div>
        <div className="visit-ranking-controls"><label className="visit-search"><Search size={17} /><input value={search} onChange={(e) => setSearch(e.target.value)} placeholder={t('visitSearch')} aria-label={t('visitSearch')} /></label><label className="visit-sort"><ArrowDown size={15} /><select value={sort} onChange={(e) => { setSort(e.target.value); setPage(0) }} aria-label={t('visitSort')}><option value="visits">{t('visitSortViews')}</option><option value="visitors">{t('visitSortUsers')}</option></select></label></div>
        {valid && hasCurrentReport && <>
          {report.items.length ? <div className="visit-table-wrap"><table className="visit-table"><thead><tr><th>{t('visitEntity')}</th><th>{t('visitTotal')}</th><th>{t('visitUnique')}</th><th>{t('visitAccounts')}</th><th>{t('visitLast')}</th></tr></thead><tbody>{report.items.map((item, index) => <tr key={item.id}>
            <td><div className="visit-entity"><span className="visit-rank">{formatNumber(page * 25 + index + 1)}</span>{item.image ? <img src={mediaUrl(item.image)} alt="" loading="lazy" /> : <span className="visit-no-image"><Eye size={18} /></span>}<span><strong>{item.name || t('visitDeleted')}</strong><small>#{item.id}</small></span></div></td>
            <td className="visit-numeric"><strong>{formatNumber(item.visits)}</strong></td><td className="visit-numeric">{formatNumber(item.visitors)}</td><td className="visit-numeric">{formatNumber(item.users)}</td><td>{formatDateTime(item.lastVisit)}</td>
          </tr>)}</tbody></table></div> : <div className="visit-empty"><Eye size={28} /><h3>{t(query ? 'visitNoMatch' : 'visitEmpty')}</h3><p>{t(query ? 'visitSearchHint' : 'visitEmptyHint')}</p></div>}
          {(page > 0 || report.hasMore) && <nav className="visit-pagination" aria-label={t('visitRanking')}><button disabled={!page || loading} onClick={() => setPage((p) => p - 1)} aria-label={t('previousPage')}><ChevronLeft size={18} /></button><span>{formatNumber(page + 1)}</span><button disabled={!report.hasMore || loading} onClick={() => setPage((p) => p + 1)} aria-label={t('nextPage')}><ChevronRight size={18} /></button></nav>}
        </>}
      </section>
    </div>
    <aside className="visit-explanation"><strong>{t('visitDefinitionTitle')}</strong><p>{t('visitDefinitions')}</p><p>{t('visitCoverage')}</p>{report?.firstEventAt && <small>{t('visitSince', { date: formatDateTime(report.firstEventAt) })}</small>}</aside>
  </div>
}
