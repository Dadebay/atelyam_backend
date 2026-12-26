import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import { ArrowDown, ArrowUp, Bell, ChevronLeft, ChevronRight, ChevronsUpDown, Search, Users } from 'lucide-react'
import { request, type AppUser, type ListResponse, type OtpRecord, type PushAudience, type PushAudienceCounts } from './api'
import { useI18n } from './i18n'
import { UserDetail } from './UserDetail'
import { BroadcastPush } from './BroadcastPush'

const empty = <T,>(): ListResponse<T> => ({ items: [], nextOffset: 0, hasMore: false })

function usePrivateList<T>(path: string) {
  const [list, setList] = useState<ListResponse<T>>(empty)
  const [loading, setLoading] = useState(true)
  const [loadingMore, setLoadingMore] = useState(false)
  const [error, setError] = useState(false)
  const pathRef = useRef(path)
  pathRef.current = path

  useEffect(() => {
    let current = true
    setLoading(true)
    setError(false)
    request<ListResponse<T>>(path).then((result) => {
      if (current) setList(result)
    }).catch(() => {
      if (current) setError(true)
    }).finally(() => {
      if (current) setLoading(false)
    })
    return () => { current = false }
  }, [path])

  async function loadMore() {
    if (loadingMore || !list.hasMore) return
    setLoadingMore(true)
    setError(false)
    try {
      const separator = path.includes('?') ? '&' : '?'
      const next = await request<ListResponse<T>>(`${path}${separator}offset=${list.nextOffset}`)
      setList({ items: [...list.items, ...next.items], nextOffset: next.nextOffset, hasMore: next.hasMore, pendingCount: next.pendingCount ?? list.pendingCount, totalCount: next.totalCount ?? list.totalCount })
    } catch {
      setError(true)
    } finally {
      setLoadingMore(false)
    }
  }

  const refresh = useCallback(async () => {
    try {
      const result = await request<ListResponse<T>>(path)
      if (pathRef.current === path) {
        setList(result)
        setError(false)
      }
    } catch {
      if (pathRef.current === path) setError(true)
    }
  }, [path])

  return { list, loading, loadingMore, error, loadMore, refresh }
}

function SearchForm({ value, onChange, onSubmit, label }: {
  value: string; onChange: (value: string) => void; onSubmit: () => void; label: string
}) {
  const { t } = useI18n()
  function submit(event: FormEvent) { event.preventDefault(); onSubmit() }
  return <form className="private-search" onSubmit={submit}>
    <label className="search-field"><Search size={18} /><input value={value} onChange={(event) => onChange(event.target.value)} placeholder={label} aria-label={label} maxLength={80} /></label>
    <button className="search-submit" type="submit">{t('search')}</button>
  </form>
}

function pageNumbers(page: number, totalPages: number): (number | '…')[] {
  const visible = new Set([1, 2, totalPages - 1, totalPages, page - 1, page, page + 1])
  if (page <= 3) [3, 4, 5].forEach((number) => visible.add(number))
  if (page >= totalPages - 2) [totalPages - 3, totalPages - 2].forEach((number) => visible.add(number))
  const numbers = [...visible].filter((number) => number >= 1 && number <= totalPages).sort((a, b) => a - b)
  const result: (number | '…')[] = []
  numbers.forEach((number, index) => {
    if (index > 0 && number - numbers[index - 1] > 1) {
      if (number - numbers[index - 1] === 2) result.push(number - 1)
      else result.push('…')
    }
    result.push(number)
  })
  return result
}

export function Pagination({ page, total, pageSize, onPage }: { page: number; total: number; pageSize: number; onPage: (page: number) => void }) {
  const { t, formatNumber } = useI18n()
  if (total === 0) return null
  const totalPages = Math.ceil(total / pageSize)
  const start = (page - 1) * pageSize + 1
  const end = Math.min(page * pageSize, total)
  return <nav className="pagination" aria-label={t('pages')}>
    <span className="pagination-summary">{t('showingRecords', { start: formatNumber(start), end: formatNumber(end), total: formatNumber(total) })}</span>
    <div className="pagination-buttons">
      <button disabled={page === 1} onClick={() => onPage(page - 1)} aria-label={t('previousPage')}><ChevronLeft size={16} /><span>{t('previousPage')}</span></button>
      {pageNumbers(page, totalPages).map((number, index) => number === '…'
        ? <span className="pagination-ellipsis" key={`gap-${index}`}>…</span>
        : <button key={number} className={number === page ? 'current' : ''} aria-current={number === page ? 'page' : undefined} aria-label={t('pageNumber', { number })} onClick={() => onPage(number)}>{formatNumber(number)}</button>)}
      <button disabled={page === totalPages} onClick={() => onPage(page + 1)} aria-label={t('nextPage')}><span>{t('nextPage')}</span><ChevronRight size={16} /></button>
    </div>
  </nav>
}


type SortState = { key: string; dir: 'asc' | 'desc' } | null
type SortValue = string | number | boolean | null | undefined

export function useSort<T>(items: T[], getters: Record<string, (item: T) => SortValue>) {
  const [sort, setSort] = useState<SortState>(null)
  const sorted = useMemo(() => {
    if (!sort) return items
    const get = getters[sort.key]
    const factor = sort.dir === 'asc' ? 1 : -1
    return [...items].sort((a, b) => {
      const x = get(a), y = get(b)
      if (x == null || x === '') return y == null || y === '' ? 0 : 1
      if (y == null || y === '') return -1
      if (typeof x === 'number' && typeof y === 'number') return (x - y) * factor
      return String(x).localeCompare(String(y), undefined, { numeric: true, sensitivity: 'base' }) * factor
    })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [items, sort])
  const toggle = (key: string) => setSort((current) => !current || current.key !== key ? { key, dir: 'asc' } : current.dir === 'asc' ? { key, dir: 'desc' } : null)
  return { sorted, sort, toggle }
}

export function SortTh({ label, field, sort, onSort }: { label: string; field: string; sort: SortState; onSort: (key: string) => void }) {
  const active = sort?.key === field
  const Icon = !active ? ChevronsUpDown : sort.dir === 'asc' ? ArrowUp : ArrowDown
  return <th aria-sort={active ? (sort.dir === 'asc' ? 'ascending' : 'descending') : 'none'}><button type="button" className={`sort-button${active ? ' active' : ''}`} onClick={() => onSort(field)}>{label}<Icon size={13} /></button></th>
}

function userPhone(username: string): string {
  return /^\d{8}$/.test(username) ? `+993 ${username}` : /^\d{9}$/.test(username) ? `+998 ${username}` : username
}

export function UsersPage() {
  const { t, formatDate, formatNumber } = useI18n()
  const [draft, setDraft] = useState('')
  const [query, setQuery] = useState('')
  const [page, setPage] = useState(1)
  const [selectedUser, setSelectedUser] = useState<AppUser | null>(null)
  const [showBroadcast, setShowBroadcast] = useState<PushAudience | null>(null)
  const [inactiveCount, setInactiveCount] = useState<number | null>(null)
  useEffect(() => { request<PushAudienceCounts>('/push/audiences').then((counts) => setInactiveCount(counts.inactive.accounts)).catch(() => {}) }, [])
  const tableRef = useRef<HTMLDivElement>(null)
  const { list, loading, error } = usePrivateList<AppUser>(`/users?query=${encodeURIComponent(query)}&offset=${(page - 1) * 30}`)
  useEffect(() => {
    const timer = window.setTimeout(() => { setQuery(draft.trim()); setPage(1) }, 350)
    return () => window.clearTimeout(timer)
  }, [draft])
  const accountType = (item: AppUser) => item.superuser ? 0 : item.staff ? 1 : item.businessCount > 0 ? 2 : 3
  const { sorted: sortedUsers, sort: userSort, toggle: toggleUserSort } = useSort(list.items, {
    phone: (i) => i.phone, name: (i) => i.name, type: accountType, device: (i) => i.deviceModel || i.devicePlatform,
    products: (i) => i.productCount, joined: (i) => i.joined ? new Date(i.joined).getTime() : null, status: (i) => Number(i.active),
  })
  function goPage(next: number) { setPage(next); tableRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }) }
  return <div className="page list-page otp-page users-page">
    <div className="list-controls"><div className="users-actions"><button className="primary-button" onClick={() => setShowBroadcast('all')}><Bell size={16} /> {t('broadcastPush')}</button>{inactiveCount !== null && <button className="quiet-button inactive-push-button" onClick={() => setShowBroadcast('inactive')}><Bell size={16} /> {t('inactivePush', { count: formatNumber(inactiveCount) })}</button>}<div className="page-count"><Users size={15} /> {formatNumber(list.totalCount ?? 0)}</div></div><SearchForm value={draft} onChange={setDraft} onSubmit={() => { setQuery(draft.trim()); setPage(1) }} label={t('userSearch')} /></div>
    {error && <div className="banner-error private-error" role="alert">{t('loadError')}</div>}
    <div ref={tableRef} className="table-wrap otp-table"><table><thead><tr><SortTh label={t('phoneOrUsername')} field="phone" sort={userSort} onSort={toggleUserSort} /><SortTh label={t('name')} field="name" sort={userSort} onSort={toggleUserSort} /><SortTh label={t('accountType')} field="type" sort={userSort} onSort={toggleUserSort} /><SortTh label={t('device')} field="device" sort={userSort} onSort={toggleUserSort} /><SortTh label={t('products')} field="products" sort={userSort} onSort={toggleUserSort} /><SortTh label={t('joined')} field="joined" sort={userSort} onSort={toggleUserSort} /><SortTh label={t('status')} field="status" sort={userSort} onSort={toggleUserSort} /></tr></thead><tbody>
      {!loading && sortedUsers.map((item) => <tr key={item.id} className="user-row" tabIndex={0} onClick={() => setSelectedUser(item)} onKeyDown={(event) => { if (event.key === 'Enter') setSelectedUser(item) }}><td><div className="item-cell"><span className="table-initial">{(item.name || item.phone).slice(0, 1).toUpperCase()}</span><span><strong>{userPhone(item.phone)}</strong><small>#{item.id}</small></span></div></td><td>{item.name || '—'}</td><td>{item.superuser ? t('admin') : item.staff ? t('staff') : item.businessCount > 0 ? t('businessOwner') : t('member')}</td><td>{item.deviceModel || (item.devicePlatform ? item.devicePlatform.toUpperCase() : t('unknownDevice'))}</td><td>{formatNumber(item.productCount)}</td><td>{formatDate(item.joined)}</td><td><span className={`status ${item.active ? 'status-active' : 'status-inactive'}`}><span className="status-dot" />{t(item.active ? 'active' : 'inactive')}</span></td></tr>)}
    </tbody></table>{loading ? <div className="table-empty">{t('loading')}</div> : !list.items.length && !error ? <div className="table-empty">{t('userEmpty')}</div> : null}</div>
    {!loading && list.totalCount !== undefined && <Pagination page={page} total={list.totalCount} pageSize={30} onPage={goPage} />}
    {selectedUser && <UserDetail key={selectedUser.id} user={selectedUser} onClose={() => setSelectedUser(null)} />}
    {showBroadcast && <BroadcastPush initialAudience={showBroadcast} onClose={() => setShowBroadcast(null)} />}
  </div>
}

type OtpState = 'all' | 'sent' | 'unsent' | 'used'

export function OtpsPage() {
  const { t, formatDateTime, formatNumber } = useI18n()
  const [draft, setDraft] = useState('')
  const [query, setQuery] = useState('')
  const [state, setState] = useState<OtpState>('all')
  const [page, setPage] = useState(1)
  const [sending, setSending] = useState('')
  const [queued, setQueued] = useState('')
  const [queuedReady, setQueuedReady] = useState(false)
  const [resendError, setResendError] = useState(false)
  const tableRef = useRef<HTMLDivElement>(null)
  const pageSize = 30
  const { list, loading, error, refresh } = usePrivateList<OtpRecord>(`/otps?state=${state}&query=${encodeURIComponent(query)}&offset=${(page - 1) * pageSize}`)
  useEffect(() => {
    const timer = window.setTimeout(() => { setQuery(draft.trim()); setPage(1) }, 350)
    return () => window.clearTimeout(timer)
  }, [draft])
  useEffect(() => {
    if (!queued) return
    const timer = window.setInterval(() => { void refresh() }, 5000)
    return () => window.clearInterval(timer)
  }, [queued, refresh])
  useEffect(() => {
    if (!queued || !queuedReady || loading) return
    const item = list.items.find((entry) => `${entry.region}-${entry.id}` === queued)
    if (!item || item.sent || item.used) {
      setQueued('')
      setQueuedReady(false)
    }
  }, [queued, queuedReady, loading, list])
  const { sorted: sortedOtps, sort: otpSort, toggle: toggleOtpSort } = useSort(list.items, {
    phone: (i) => `${i.region}${i.phone}`, code: (i) => i.code, status: (i) => i.used ? 2 : i.sent ? 1 : 0, created: (i) => i.created ? new Date(i.created).getTime() : null,
  })
  const phoneWithCountry = (item: OtpRecord) => `+${item.region === 'TM' ? '993' : '998'} ${item.phone}`
  function goPage(next: number) { setPage(next); tableRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }) }
  async function resendOtp(item: OtpRecord) {
    if (sending) return
    const key = `${item.region}-${item.id}`
    setSending(key)
    setQueued('')
    setResendError(false)
    setQueuedReady(false)
    try {
      await request(`/otps/${item.region}/${item.id}/resend`, { method: 'POST' })
      setQueued(key)
      await refresh()
      setQueuedReady(true)
    } catch {
      setResendError(true)
    } finally {
      setSending('')
    }
  }
  return <div className="page list-page otp-page">
    <div className="list-controls"><div className="tabs otp-tabs" role="group" aria-label={t('otpCodes')}>{(['all', 'sent', 'unsent', 'used'] as OtpState[]).map((item) => <button key={item} aria-pressed={state === item} className={state === item ? 'selected' : ''} onClick={() => { setState(item); setPage(1) }}>{t(item)}{item === 'unsent' && list.pendingCount !== undefined && <span className="tab-count">{formatNumber(list.pendingCount)}</span>}</button>)}</div><SearchForm value={draft} onChange={setDraft} onSubmit={() => { setQuery(draft.trim()); setPage(1) }} label={t('otpSearch')} /></div>
    {error && <div className="banner-error private-error" role="alert">{t('loadError')}</div>}
    {resendError && <div className="banner-error private-error" role="alert">{t('resendCodeError')}</div>}
    {queued && <p className="otp-queued-note" role="status">{t('resendQueuedHint')}</p>}
    <div className="otp-results" aria-busy={loading}>
      <div ref={tableRef} className="table-wrap otp-table"><table><thead><tr><SortTh label={t('phone')} field="phone" sort={otpSort} onSort={toggleOtpSort} /><SortTh label={t('code')} field="code" sort={otpSort} onSort={toggleOtpSort} /><SortTh label={t('status')} field="status" sort={otpSort} onSort={toggleOtpSort} /><SortTh label={t('created')} field="created" sort={otpSort} onSort={toggleOtpSort} /><th>{t('action')}</th></tr></thead><tbody>
        {sortedOtps.map((item) => { const key = `${item.region}-${item.id}`; return <tr key={key} className="read-only-row"><td><strong className="private-phone">{phoneWithCountry(item)}</strong></td><td><div className="code-cell"><code>{item.code}</code></div></td><td><span className={`status ${item.used ? 'status-active' : item.sent ? 'status-active' : 'status-pending'}`}><span className="status-dot" />{t(item.used ? 'used' : item.sent ? 'sent' : 'unsent')}</span></td><td>{formatDateTime(item.created)}</td><td>{!item.used && <button className="otp-resend-button" aria-label={`${t('resendCode')} ${phoneWithCountry(item)}`} disabled={Boolean(sending) || queued === key} onClick={() => void resendOtp(item)}>{t(sending === key ? 'resendingCode' : queued === key ? 'codeQueued' : 'resendCode')}</button>}</td></tr> })}
      </tbody></table>{!loading && !list.items.length && !error && <div className="table-empty">{t('otpEmpty')}</div>}</div>
      {list.totalCount !== undefined && <Pagination page={page} total={list.totalCount} pageSize={pageSize} onPage={goPage} />}
      {loading && <div className="otp-loading" role="status">{t('loading')}</div>}
    </div>
  </div>
}
