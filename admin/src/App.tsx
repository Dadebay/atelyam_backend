import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  Activity, ArrowRight, BarChart3, Check, ChevronLeft, ChevronRight, Clock3, Compass, Eye, LayoutDashboard,
  Home, KeyRound, Languages, LogOut, Menu, Package, Search, ShieldCheck, Store, Tags, Users, X,
} from 'lucide-react'
import {
  mediaUrl, request, type AdminUser, type AppUser, type Business, type BusinessProduct, type Event,
  type ListResponse, type Overview, type Product,
} from './api'
import { languageNames, useI18n, type Language } from './i18n'
import { OtpsPage, Pagination, SortTh, UsersPage, useSort } from './PrivateLists'
import { HomeContentPage } from './HomeContentPage'
import { DiscoveryFeedPage } from './DiscoveryFeedPage'
import { ProductCategoriesPage } from './ProductCategoriesPage'
import { AdminAccountsPage } from './AdminAccountsPage'
import { VisitAnalyticsPage } from './VisitAnalyticsPage'

type Section = 'overview' | 'analytics' | 'homeContent' | 'discoveryFeed' | 'productCategories' | 'products' | 'businesses' | 'users' | 'otps' | 'activity' | 'adminAccounts'
type Selection = { kind: 'product'; item: Product } | { kind: 'business'; item: Business }
type ProductState = 'pending' | 'approved' | 'rejected' | 'all'
type BusinessState = 'pending' | 'active' | 'inactive' | 'all'

// Sent to app users, so it is Turkmen like the app's other notifications.
const REJECT_TITLE = 'Biznes ýüz tutmaňyz ret edildi.'
const rejectBody = (reason: string) => `Sebäbi: ${reason}\nBiznes maglumatlaryňyzy düzediň, soň täzeden barlarys.`

function initials(value: string) {
  return value.trim().split(/\s+/).slice(0, 2).map((part) => part[0]?.toUpperCase()).join('') || 'A'
}

function Status({ value }: { value: string }) {
  const { t } = useI18n()
  const pending = value === 'pending'
  return <span className={`status ${pending ? 'status-pending' : value === 'inactive' || value === 'rejected' ? 'status-inactive' : 'status-active'}`}>
    <span className="status-dot" />{t(pending ? 'inReview' : value === 'inactive' ? 'inactive' : value === 'rejected' ? 'rejected' : value === 'active' ? 'active' : 'live')}
  </span>
}

function Photo({ src, alt, className = '' }: { src: string; alt: string; className?: string }) {
  const { t } = useI18n()
  return src
    ? <img className={className} src={mediaUrl(src)} alt={alt} loading="lazy" />
    : <div className={`${className} photo-placeholder`} aria-label={t('noImage')}><Package size={22} strokeWidth={1.5} /></div>
}

function socialUrl(value: string, prefix: string): string {
  const v = value.trim()
  if (/^https?:\/\//i.test(v)) return v
  return prefix + v.replace(/^@/, '').replace(/^\/+/, '')
}

function phoneLabel(value: string): string {
  const phone = value.trim()
  return /^\d{8}$/.test(phone) ? `+993 ${phone}` : /^\d{9}$/.test(phone) ? `+998 ${phone}` : phone
}

function BusinessLogo({ item, preview = false }: { item: Business; preview?: boolean }) {
  const [brokenSrc, setBrokenSrc] = useState('')
  const name = item.name || item.owner
  return item.image && item.image !== brokenSrc
    ? <img className="business-logo" src={mediaUrl(item.image)} alt="" loading="lazy" onError={() => setBrokenSrc(item.image)} />
    : <span className={preview ? 'preview-initial' : 'table-initial'}>{initials(name)}</span>
}

function LanguageSelect({ className = '' }: { className?: string }) {
  const { language, setLanguage, t } = useI18n()
  return <label className={`language-select ${className}`}><Languages size={16} /><span className="sr-only">{t('language')}</span><select aria-label={t('language')} value={language} onChange={(event) => setLanguage(event.target.value as Language)}>{(Object.entries(languageNames) as [Language, string][]).map(([code, name]) => <option key={code} value={code}>{name}</option>)}</select></label>
}

function Login({ onSuccess }: { onSuccess: (user: AdminUser) => void }) {
  const { t } = useI18n()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const user = await request<AdminUser>('/login', { method: 'POST', body: JSON.stringify({ username, password }) })
      onSuccess(user)
    } catch {
      setError(t('loginError'))
    } finally {
      setBusy(false)
    }
  }

  return <main className="login-page">
    <div className="login-art">
      <div className="login-art-inner">
        <img className="login-mark" src="/logo-dark.png" alt="Atelýam" />
        <div className="login-illustration" aria-hidden="true">
          <div className="illustration-circle" />
          <div className="illustration-card illustration-card-back" />
          <div className="illustration-card illustration-card-front"><span>Atelýam</span><div className="illustration-thread" /></div>
        </div>
        <p>{t('loginArt')}</p>
      </div>
    </div>
    <div className="login-form-wrap"><LanguageSelect className="login-language" />
      <form className="login-form" onSubmit={submit}>
        <span className="login-kicker">{t('loginKicker')}</span>
        <h1>{t('welcome')}</h1>
        <p>{t('loginIntro')}</p>
        <label htmlFor="username">{t('username')}</label>
        <input id="username" autoComplete="username" value={username} onChange={(event) => setUsername(event.target.value)} required />
        <label htmlFor="password">{t('password')}</label>
        <input id="password" type="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} required />
        {error && <div className="form-error" role="alert">{error}</div>}
        <button className="primary-button login-button" disabled={busy}>{t(busy ? 'loginBusy' : 'enterStudio')}<ArrowRight size={18} /></button>
        <span className="login-note"><ShieldCheck size={16} /> {t('authorizedOnly')}</span>
      </form>
    </div>
  </main>
}

function groupEventsByDay(items: Event[]) {
  const groups: { day: string; items: Event[] }[] = []
  for (const item of items) {
    const day = new Date(item.created).toDateString()
    const last = groups[groups.length - 1]
    if (last && last.day === day) last.items.push(item)
    else groups.push({ day, items: [item] })
  }
  return groups
}

function Nav({ section, choose, close, superuser, otpPendingCount, counts }: { section: Section; choose: (section: Section) => void; close: () => void; superuser: boolean; otpPendingCount: number | null; counts: Partial<Record<Section, number | undefined>> }) {
  const { t, formatNumber } = useI18n()
  const groups = [
    [
      { id: 'overview', label: t('overview'), icon: LayoutDashboard },
      { id: 'analytics', label: t('analytics'), icon: BarChart3 },
      { id: 'homeContent', label: t('homeContent'), icon: Home },
      { id: 'discoveryFeed', label: t('discoveryFeed'), icon: Compass },
      { id: 'productCategories', label: t('productCategories'), icon: Tags },
    ],
    [
      { id: 'products', label: t('products'), icon: Package },
      { id: 'businesses', label: t('businesses'), icon: Store },
      ...(superuser ? [{ id: 'users' as const, label: t('users'), icon: Users }] : []),
    ],
    [
      ...(superuser ? [{ id: 'otps' as const, label: t('otpCodes'), icon: KeyRound }] : []),
      { id: 'activity', label: t('activity'), icon: Activity },
      { id: 'adminAccounts', label: t('adminAccounts'), icon: ShieldCheck },
    ],
  ] as const
  return <nav className="nav-list" aria-label={t('managementDesk')}>
    {groups.map((group, index) => <div className="nav-group" key={index}>
      {group.map(({ id, label, icon: Icon }) => <button key={id} className={`nav-link ${section === id ? 'active' : ''}`} aria-current={section === id ? 'page' : undefined} onClick={() => { choose(id); close() }}>
        <span className="nav-icon"><Icon size={18} strokeWidth={1.9} /></span><span className="nav-label">{label}</span>{(() => { const count = id === 'otps' ? otpPendingCount : counts[id]; return count !== null && count !== undefined ? <span className="nav-count">{formatNumber(count)}</span> : null })()}
      </button>)}
    </div>)}
  </nav>
}

function Detail({ selection, onClose, onApprove, onReject, onModerateProduct, approving, superuser }: { selection: Selection; onClose: () => void; onApprove: () => void; onReject: (reason?: string) => void; onModerateProduct: (id: number, action: 'approve' | 'reject') => void; approving: boolean; superuser: boolean }) {
  const { t, formatDate, formatDateTime, formatNumber } = useI18n()
  const [confirm, setConfirm] = useState(false)
  const [rejectConfirm, setRejectConfirm] = useState(false)
  const [productDecision, setProductDecision] = useState<'approve' | 'reject' | null>(null)
  const [reason, setReason] = useState('')
  const product = selection.kind === 'product' ? selection.item : null
  const business = selection.kind === 'business' ? selection.item : null
  const businessId = business?.id
  const [businessProducts, setBusinessProducts] = useState<ListResponse<BusinessProduct> | null>(null)
  const [businessProductsLoading, setBusinessProductsLoading] = useState(Boolean(businessId))
  const [businessProductsError, setBusinessProductsError] = useState(false)
  const [activeProduct, setActiveProduct] = useState<BusinessProduct | null>(null)
  const [account, setAccount] = useState<AppUser | null>(null)
  const [accountLoading, setAccountLoading] = useState(false)
  useEffect(() => {
    if (!businessId || !superuser) return
    let current = true
    setAccountLoading(true)
    request<AppUser>(`/businesses/${businessId}/owner`)
      .then((result) => { if (current) setAccount(result) })
      .catch(() => { if (current) setAccount(null) })
      .finally(() => { if (current) setAccountLoading(false) })
    return () => { current = false }
  }, [businessId, superuser])
  const pending = product ? product.pending && !product.rejected : business?.status === 'pending'

  useEffect(() => {
    if (!businessId) return
    let active = true
    setBusinessProductsLoading(true)
    setBusinessProductsError(false)
    request<ListResponse<BusinessProduct>>(`/businesses/${businessId}/products`).then((result) => {
      if (active) setBusinessProducts(result)
    }).catch(() => {
      if (active) setBusinessProductsError(true)
    }).finally(() => {
      if (active) setBusinessProductsLoading(false)
    })
    return () => { active = false }
  }, [businessId])

  async function loadMoreBusinessProducts() {
    if (!businessId || businessProductsLoading || (!businessProducts?.hasMore && !businessProductsError)) return
    const offset = businessProducts?.nextOffset ?? 0
    setBusinessProductsLoading(true)
    setBusinessProductsError(false)
    try {
      const next = await request<ListResponse<BusinessProduct>>(`/businesses/${businessId}/products?offset=${offset}`)
      setBusinessProducts({ ...next, items: [...(businessProducts?.items ?? []), ...next.items] })
    } catch {
      setBusinessProductsError(true)
    } finally {
      setBusinessProductsLoading(false)
    }
  }

  useEffect(() => {
    if (!business) return
    const onKey = (event: KeyboardEvent) => { if (event.key !== 'Escape' || approving) return; if (activeProduct) setActiveProduct(null); else onClose() }
    document.addEventListener('keydown', onKey)
    const previous = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => { document.removeEventListener('keydown', onKey); document.body.style.overflow = previous }
  }, [business, approving, onClose, activeProduct])

  if (business) {
    const name = business.name || business.owner
    return <div className="modal-layer" role="presentation" onMouseDown={(event) => { if (!approving && event.target === event.currentTarget) onClose() }}>
      <div className="user-modal business-modal" role="dialog" aria-modal="true" aria-label={t('businessReview')}>
        <header className="user-modal-head">
          <div className="user-modal-avatar business-modal-logo">{business.image ? <img src={mediaUrl(business.image)} alt="" /> : initials(name)}</div>
          <div className="user-modal-title">
            <h2>{name}</h2>
            <p>{business.owner}<span className="user-modal-id">#{business.id}</span></p>
            <div className="user-modal-badges"><Status value={business.status} /></div>
          </div>
          <button className="user-modal-close" onClick={onClose} disabled={approving} aria-label={t('close')}><X size={20} /></button>
        </header>
        {activeProduct ? <div className="user-modal-body">
          <button type="button" className="product-back" onClick={() => { setActiveProduct(null); setProductDecision(null) }}><ChevronLeft size={16} /> {t('businessProducts')}</button>
          <div className="product-detail">
            <Photo src={activeProduct.image} alt={activeProduct.name} className="product-detail-image" />
            <div className="product-detail-info">
              <div className="product-detail-head"><h3>{activeProduct.name}</h3><Status value={activeProduct.rejected ? 'rejected' : activeProduct.pending ? 'pending' : 'approved'} /></div>
              <dl className="product-detail-grid">
                <div><dt>{t('category')}</dt><dd>{activeProduct.category || '—'}</dd></div>
                <div><dt><Eye size={14} /></dt><dd>{t('viewCount', { count: formatNumber(activeProduct.viewCount) })}</dd></div>
                <div><dt>{t('business')}</dt><dd>{name}</dd></div>
                <div><dt>ID</dt><dd>#{activeProduct.id}</dd></div>
              </dl>
            </div>
          </div>
        </div> : <div className="user-modal-body">
          <div className="user-modal-stats">
            <div><span><Store size={15} /> {t('accountOwner')}</span><strong>{business.owner}</strong></div>
            <div><span><Package size={15} /> {t('productCount')}</span><strong>{formatNumber(business.productCount)}</strong></div>
            <div><span><Clock3 size={15} /> {t('applicationDate')}</span><strong>{formatDate(business.created)}</strong></div>
          </div>
          <section className="user-modal-card business-info-card" aria-label={t('business')}>
            <h3>{t('business')}</h3>
            {business.description && <p className="business-description">{business.description}</p>}
            <dl className="account-grid">
              <div><dt>{t('phone')}</dt><dd>{business.phone ? <a href={`tel:${phoneLabel(business.phone).replace(/\s/g, '')}`}>{phoneLabel(business.phone)}</a> : '—'}</dd></div>
              <div><dt>Adres</dt><dd>{business.address || '—'}</dd></div>
              <div><dt>Instagram</dt><dd>{business.instagram ? <a href={socialUrl(business.instagram, 'https://instagram.com/')} target="_blank" rel="noreferrer noopener">{business.instagram}</a> : '—'}</dd></div>
              <div><dt>TikTok</dt><dd>{business.tiktok ? <a href={socialUrl(business.tiktok, 'https://tiktok.com/@')} target="_blank" rel="noreferrer noopener">{business.tiktok}</a> : '—'}</dd></div>
              <div><dt>YouTube</dt><dd>{business.youtube ? <a href={socialUrl(business.youtube, 'https://youtube.com/@')} target="_blank" rel="noreferrer noopener">{business.youtube}</a> : '—'}</dd></div>
              <div><dt>Web</dt><dd>{business.website ? <a href={socialUrl(business.website, 'https://')} target="_blank" rel="noreferrer noopener">{business.website}</a> : '—'}</dd></div>
              {business.lat && business.long && <div><dt>Konum</dt><dd><a href={`https://www.google.com/maps?q=${encodeURIComponent(`${business.lat},${business.long}`)}`} target="_blank" rel="noreferrer noopener">{business.lat}, {business.long}</a></dd></div>}
            </dl>
          </section>
          <section className="user-modal-card account-card" aria-label={t('accountOwner')}>
            <h3>{t('accountOwner')}</h3>
            {account ? (() => {
              const minutes = Math.floor(account.totalSeconds / 60)
              const duration = minutes < 1 ? t('lessThanMinute') : `${formatNumber(Math.floor(minutes / 60))} ${t('hours')} ${formatNumber(minutes % 60)} ${t('minutes')}`
              const phone = /^\d{8}$/.test(account.phone) ? `+993 ${account.phone}` : /^\d{9}$/.test(account.phone) ? `+998 ${account.phone}` : account.phone
              return <dl className="account-grid">
                <div><dt>{t('name')}</dt><dd>{account.name || '—'}</dd></div>
                <div><dt>{t('phoneOrUsername')}</dt><dd>{phone}</dd></div>
                <div><dt>{t('accountType')}</dt><dd>{account.superuser ? t('admin') : account.staff ? t('staff') : account.businessCount > 0 ? t('businessOwner') : t('member')}</dd></div>
                <div><dt>{t('status')}</dt><dd>{t(account.active ? 'active' : 'inactive')}</dd></div>
                <div><dt>{t('joined')}</dt><dd>{account.joined ? formatDate(account.joined) : '—'}</dd></div>
                <div><dt>{t('businesses')}</dt><dd>{formatNumber(account.businessCount)}</dd></div>
                <div><dt>{t('lastActive')}</dt><dd>{account.lastSeen ? formatDateTime(account.lastSeen) : t('noActivityYet')}</dd></div>
                <div><dt>{t('totalAppTime')}</dt><dd>{account.lastSeen ? duration : t('noActivityYet')}</dd></div>
                <div><dt>{t('registeredDevices')}</dt><dd>{formatNumber(account.deviceCount)}</dd></div>
                <div><dt>{t('device')}</dt><dd>{account.deviceModel || (account.devicePlatform ? account.devicePlatform.toUpperCase() : t('unknownDevice'))}</dd></div>
              </dl>
            })() : <p className="insight-empty">{accountLoading ? t('loading') : '—'}</p>}
          </section>
          <section className="user-modal-card business-modal-products" aria-label={t('businessProducts')}>
            <h3>{t('businessProducts')} <small>{t('productTotal', { count: formatNumber(business.productCount) })}</small></h3>
            {businessProducts?.items.length ? <div className="business-products-grid">{businessProducts.items.map((item) => <button type="button" className="business-product-card" key={item.id} onClick={() => { setActiveProduct(item); setProductDecision(null) }} aria-label={item.name}>
              <Photo src={item.image} alt={item.name} className="business-product-image" />
                <div className="business-product-info"><strong title={item.name}>{item.name}</strong><small>{item.category}</small><div className="business-product-meta"><span><Eye size={14} aria-hidden="true" />{t('viewCount', { count: formatNumber(item.viewCount) })}</span><Status value={item.rejected ? 'rejected' : item.pending ? 'pending' : 'approved'} /></div></div>
            </button>)}</div> : !businessProductsLoading && !businessProductsError && <p className="business-products-empty">{t('businessProductsEmpty')}</p>}
            {businessProductsLoading && <p className="business-products-message" role="status">{t('loading')}</p>}
            {businessProductsError && <p className="business-products-message" role="alert">{t('loadError')}</p>}
            {(businessProducts?.hasMore || businessProductsError) && <button className="business-products-more" onClick={loadMoreBusinessProducts} disabled={businessProductsLoading}>{t(businessProductsError ? 'retry' : 'moreProducts')}</button>}
          </section>
        </div>}
        {activeProduct && superuser && <footer className="business-modal-footer">
          <p>{productDecision === 'reject' || (!activeProduct.pending && !activeProduct.rejected) ? t('productRejectEffect') : t('productApprovalEffect')}</p>
          {productDecision ? <div className="confirm-row"><button className="quiet-button" onClick={() => setProductDecision(null)}>{t('cancel')}</button><button className={productDecision === 'reject' ? 'danger-button' : 'primary-button'} disabled={approving} onClick={() => onModerateProduct(activeProduct.id, productDecision)}>{t(approving ? 'saving' : productDecision === 'reject' ? 'confirmReject' : 'confirmApprove')}</button></div> : <div className="confirm-row">{!activeProduct.rejected && <button className="danger-button" onClick={() => setProductDecision('reject')}>{t('reject')}</button>}{(activeProduct.pending || activeProduct.rejected) && <button className="primary-button" onClick={() => setProductDecision('approve')}>{t('approve')}</button>}</div>}
        </footer>}
        {pending && superuser && !activeProduct && (rejectConfirm ? <form className="business-modal-footer business-reject-form" onSubmit={(event) => { event.preventDefault(); onReject(reason.trim()) }}>
          <label htmlFor="reject-reason">{t('rejectReason')}</label>
          <textarea id="reject-reason" value={reason} maxLength={300} rows={3} required autoFocus disabled={approving} onChange={(event) => setReason(event.target.value)} />
          <p>{account?.deviceCount === 0 ? t('rejectNoDevice') : t('rejectPreview', { message: `${REJECT_TITLE} ${rejectBody(reason.trim() || '…')}` })}</p>
          <div className="confirm-row"><button type="button" className="quiet-button" disabled={approving} onClick={() => setRejectConfirm(false)}>{t('cancel')}</button><button type="submit" className="danger-button" disabled={approving || !reason.trim()}>{t(approving ? 'saving' : 'rejectAndNotify')}</button></div>
        </form> : <footer className="business-modal-footer">
          <p>{t('businessApprovalEffect')}</p>
          {confirm ? <div className="confirm-row"><button className="quiet-button" onClick={() => setConfirm(false)}>{t('cancel')}</button><button className="primary-button" disabled={approving} onClick={onApprove}>{t(approving ? 'saving' : 'confirmApprove')}<Check size={17} /></button></div> : <div className="confirm-row"><button className="danger-button" onClick={() => setRejectConfirm(true)}>{t('reject')}</button><button className="primary-button" onClick={() => setConfirm(true)}>{t('approve')}<Check size={17} /></button></div>}
        </footer>)}
      </div>
    </div>
  }

  useEffect(() => {
    if (!product) return
    const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape' && !approving) onClose() }
    document.addEventListener('keydown', onKey)
    const previous = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => { document.removeEventListener('keydown', onKey); document.body.style.overflow = previous }
  }, [product, approving, onClose])

  if (!product) return null
  const productStatus = product.rejected ? 'rejected' : product.pending ? 'pending' : 'approved'
  return <div className="modal-layer" role="presentation" onMouseDown={(event) => { if (!approving && event.target === event.currentTarget) onClose() }}>
    <div className="user-modal product-modal" role="dialog" aria-modal="true" aria-label={t('productReview')}>
      <header className="user-modal-head">
        <div className="user-modal-title">
          <h2>{product.name}</h2>
          <p>{product.owner}<span className="user-modal-id">#{product.id}</span></p>
          <div className="user-modal-badges"><Status value={productStatus} /></div>
        </div>
        <button className="user-modal-close" onClick={onClose} disabled={approving} aria-label={t('close')}><X size={20} /></button>
      </header>
      <div className="user-modal-body">
        <div className="product-detail">
          <Photo src={product.image} alt={product.name} className="product-detail-image" />
          <div className="product-detail-info">
            <dl className="product-detail-grid product-modal-grid">
              <div><dt>{t('price')}</dt><dd>{product.price} TMT</dd></div>
              <div><dt>{t('category')}</dt><dd>{product.category || '—'}</dd></div>
              <div><dt>{t('maker')}</dt><dd>{product.owner}</dd></div>
              <div><dt>{t('createdDate')}</dt><dd>{formatDate(product.created)}</dd></div>
              <div><dt><Eye size={14} /></dt><dd>{t('viewCount', { count: formatNumber(product.viewCount) })}</dd></div>
            </dl>
            <div className="product-modal-description"><p>{product.description || t('noDescription')}</p></div>
          </div>
        </div>
      </div>
      {superuser && <footer className="business-modal-footer">
        <p>{rejectConfirm || (!product.pending && !product.rejected) ? t('productRejectEffect') : t('productApprovalEffect')}</p>
        {rejectConfirm ? <div className="confirm-row"><button className="quiet-button" onClick={() => setRejectConfirm(false)}>{t('cancel')}</button><button className="danger-button" disabled={approving} onClick={() => onReject()}>{t(approving ? 'saving' : 'confirmReject')}</button></div> : confirm ? <div className="confirm-row"><button className="quiet-button" onClick={() => setConfirm(false)}>{t('cancel')}</button><button className="primary-button" disabled={approving} onClick={onApprove}>{t(approving ? 'saving' : 'confirmApprove')}<Check size={17} /></button></div> : <div className="confirm-row">{!product.rejected && <button className="danger-button" onClick={() => setRejectConfirm(true)}>{t('reject')}</button>}{(product.pending || product.rejected) && <button className="primary-button" onClick={() => setConfirm(true)}>{t('approve')}<Check size={17} /></button>}</div>}
      </footer>}
    </div>
  </div>
}

export default function App() {
  const { t, formatDate, formatNumber, formatToday } = useI18n()
  const [user, setUser] = useState<AdminUser | null | undefined>(undefined)
  const [otpPendingCount, setOtpPendingCount] = useState<number | null>(null)
  const [section, setSection] = useState<Section>(() => window.location.hash === '#analytics' ? 'analytics' : 'overview')
  const [overview, setOverview] = useState<Overview | null>(null)
  const [products, setProducts] = useState<ListResponse<Product>>({ items: [], nextOffset: 0, hasMore: false })
  const [businesses, setBusinesses] = useState<ListResponse<Business>>({ items: [], nextOffset: 0, hasMore: false })
  const [events, setEvents] = useState<ListResponse<Event>>({ items: [], nextOffset: 0, hasMore: false })
  const [productState, setProductState] = useState<ProductState>('pending')
  const [businessState, setBusinessState] = useState<BusinessState>('pending')
  const [productPage, setProductPage] = useState(1)
  const [businessPage, setBusinessPage] = useState(1)
  const [eventPage, setEventPage] = useState(1)
  const productTableRef = useRef<HTMLDivElement>(null)
  const businessTableRef = useRef<HTMLDivElement>(null)
  const eventListRef = useRef<HTMLDivElement>(null)
  const refreshId = useRef(0)
  const [selection, setSelection] = useState<Selection | null>(null)
  const [loading, setLoading] = useState(false)
  const [working, setWorking] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [search, setSearch] = useState('')
  const [businessSearch, setBusinessSearch] = useState('')
  const [businessQuery, setBusinessQuery] = useState('')
  const [menuOpen, setMenuOpen] = useState(false)

  const refresh = useCallback(async () => {
    const current = ++refreshId.current
    setLoading(true)
    setError('')
    try {
      const [summary, productList, businessList, eventList] = await Promise.all([
        request<Overview>('/overview'),
        request<ListResponse<Product>>(`/products?state=${productState}&offset=${(productPage - 1) * 30}`),
        request<ListResponse<Business>>(`/businesses?state=${businessState}&query=${encodeURIComponent(businessQuery)}&offset=${(businessPage - 1) * 30}`),
        request<ListResponse<Event>>(`/events?offset=${(eventPage - 1) * 30}`),
      ])
      if (current === refreshId.current) {
        setOverview(summary)
        setProducts(productList)
        setBusinesses(businessList)
        setEvents(eventList)
      }
    } catch (cause) {
      if (current === refreshId.current) {
        if (cause instanceof Error && cause.message.includes('sign in')) setUser(null)
        else setError(t('loadError'))
      }
    } finally {
      if (current === refreshId.current) setLoading(false)
    }
  }, [productState, businessState, businessQuery, productPage, businessPage, eventPage])

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setBusinessPage(1)
      setBusinessQuery(businessSearch.trim())
    }, 300)
    return () => window.clearTimeout(timer)
  }, [businessSearch])

  useEffect(() => { request<AdminUser>('/me').then(setUser).catch(() => setUser(null)) }, [])
  useEffect(() => { if (user) void refresh() }, [user, refresh])
  useEffect(() => {
    if (!user?.superuser) { setOtpPendingCount(null); return }
    let current = true
    request<{ pendingCount: number }>('/otps?limit=1').then((result) => {
      if (current) setOtpPendingCount(result.pendingCount)
    }).catch(() => { if (current) setOtpPendingCount(null) })
    return () => { current = false }
  }, [user, section])
  useEffect(() => { setSearch('') }, [section])

  async function moderate(kind: 'product' | 'business', id: number, action: 'approve' | 'reject') {
    setWorking(true)
    setError('')
    try {
      await request(`/${kind === 'product' ? 'products' : 'businesses'}/${id}/${action}`, { method: 'POST' })
      setSelection(null)
      await refresh()
    } catch (cause) {
      setError(t('approvalError'))
    } finally {
      setWorking(false)
    }
  }
  function approve() { if (selection) void moderate(selection.kind, selection.item.id, 'approve') }
  async function rejectBusiness(id: number, reason: string) {
    setWorking(true)
    setError('')
    setNotice('')
    try {
      const { ownerId } = await request<{ ownerId: number }>(`/businesses/${id}/reject`, { method: 'POST', body: JSON.stringify({ reason }) })
      const push = await request<{ sent: number }>(`/users/${ownerId}/push`, {
        method: 'POST', body: JSON.stringify({ requestId: crypto.randomUUID(), title: REJECT_TITLE, body: rejectBody(reason) }),
      }).catch(() => ({ sent: 0 }))
      setSelection(null)
      await refresh()
      if (push.sent) setNotice(t('rejectNotified'))
      else setError(t('rejectNotNotified'))
    } catch {
      setError(t('approvalError'))
    } finally {
      setWorking(false)
    }
  }
  function reject(reason?: string) {
    if (selection?.kind === 'product') void moderate('product', selection.item.id, 'reject')
    else if (selection && reason) void rejectBusiness(selection.item.id, reason)
  }
  function moderateBusinessProduct(id: number, action: 'approve' | 'reject') { void moderate('product', id, action) }

  async function logout() {
    try { await request('/logout', { method: 'POST' }) } finally { setUser(null) }
  }

  function goProductPage(next: number) { setProductPage(next); productTableRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }) }
  function goBusinessPage(next: number) { setBusinessPage(next); businessTableRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }) }
  function goEventPage(next: number) { setEventPage(next); eventListRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }) }

  const matchingProducts = useMemo(() => products.items.filter((item) => `${item.name} ${item.owner} ${item.category}`.toLocaleLowerCase('tr').includes(search.toLocaleLowerCase('tr'))), [products, search])
  const { sorted: sortedProducts, sort: productSort, toggle: toggleProductSort } = useSort(matchingProducts, {
    name: (i) => i.name, category: (i) => i.category, owner: (i) => i.owner, price: (i) => Number(i.price) || 0,
    status: (i) => i.rejected ? 2 : i.pending ? 0 : 1,
  })
  const matchingBusinesses = businesses.items
  const { sorted: sortedBusinesses, sort: businessSort, toggle: toggleBusinessSort } = useSort(matchingBusinesses, {
    name: (i) => i.name || i.owner, owner: (i) => i.owner, products: (i) => i.productCount,
    created: (i) => i.created ? new Date(i.created).getTime() : null, status: (i) => i.status,
  })

  if (user === undefined) return <div className="boot-screen"><img src="/logo-light.png" alt="Atelýam" /><span>{t('studioOpening')}</span></div>
  if (!user) return <Login onSuccess={setUser} />

  return <div className="app-shell">
    <aside className={`sidebar ${menuOpen ? 'sidebar-open' : ''}`}>
      <div className="sidebar-brand"><img src="/logo-dark.png" alt="" /><div><strong>Atelýam</strong><span>Studio</span></div></div>
      <p className="sidebar-caption">{t('managementDesk')}</p>
      <Nav section={section} choose={setSection} close={() => setMenuOpen(false)} superuser={user.superuser} otpPendingCount={otpPendingCount} counts={{ products: overview?.products, businesses: overview?.businesses, users: overview?.users }} />
      <LanguageSelect className="sidebar-language" /><div className="sidebar-bottom"><div className="sidebar-user"><span className="avatar">{initials(user.username)}</span><div><strong>{user.username}</strong><small>{t(user.superuser ? 'admin' : 'staff')}</small></div></div><button className="logout-button" onClick={logout} aria-label={t('logout')}><LogOut size={19} /></button></div>
    </aside>
    {menuOpen && <button className="mobile-overlay" onClick={() => setMenuOpen(false)} aria-label={t('closeMenu')} />}
    <main className="workspace">
      <header className="topbar"><div className="topbar-left"><button className="mobile-menu icon-button" onClick={() => setMenuOpen(true)} aria-label={t('openMenu')}><Menu size={22} /></button><span>Atelýam Studio</span><ChevronRight size={15} /><strong>{t(section === 'otps' ? 'otpCodes' : section)}</strong></div><div className="topbar-right"><span className="today">{formatToday(new Date())}</span></div></header>
      {error && <div className="banner-error" role="alert">{error}<button onClick={() => setError('')} aria-label={t('close')}><X size={16} /></button></div>}
      {notice && <div className="banner-error banner-notice" role="status">{notice}<button onClick={() => setNotice('')} aria-label={t('close')}><X size={16} /></button></div>}

      {section === 'analytics' && <VisitAnalyticsPage />}
      {section === 'overview' && <div className="page overview-page overview-v2">
        <div className="metric-grid">
          <button className="metric-card" onClick={() => setSection(user.superuser ? 'users' : 'overview')}><span className="metric-icon"><Users size={22} /></span><span className="metric-label">{t('totalUsers')}</span><strong>{formatNumber(overview?.users ?? 0)}</strong></button>
          <button className="metric-card" onClick={() => { setProductState('approved'); setProductPage(1); setSection('products') }}><span className="metric-icon"><Package size={22} /></span><span className="metric-label">{t('publishedProducts')}</span><strong>{formatNumber(overview?.approvedProducts ?? 0)}</strong></button>
          <button className="metric-card" onClick={() => setSection('businesses')}><span className="metric-icon"><Store size={22} /></span><span className="metric-label">{t('businessAccounts')}</span><strong>{formatNumber(overview?.businesses ?? 0)}</strong></button>
          <button className="metric-card metric-warn" onClick={() => setSection((overview?.pendingProducts ?? 0) > 0 ? 'products' : 'businesses')}><span className="metric-icon"><Clock3 size={22} /></span><span className="metric-label">{t('nextWork')}</span><strong>{formatNumber((overview?.pendingProducts ?? 0) + (overview?.pendingBusinesses ?? 0))}</strong></button>
        </div>
        <section className="spotlight spotlight-v2" aria-label={t('nextWork')}><div className="spotlight-copy"><span className="spotlight-label">{t('nextWork')}</span><h2>{t('recordsWaiting', { count: formatNumber((overview?.pendingProducts ?? 0) + (overview?.pendingBusinesses ?? 0)) })}</h2><p>{t('pendingSummary', { products: formatNumber((overview?.pendingProducts ?? 0)), businesses: formatNumber((overview?.pendingBusinesses ?? 0)) })}</p><button onClick={() => setSection((overview?.pendingProducts ?? 0) > 0 ? 'products' : 'businesses')}>{t('startReview')} <ArrowRight size={18} /></button></div><div className="spotlight-visual"><div className="spotlight-stitch" /><div className="spotlight-photo"><Photo src={products.items[0]?.image ?? ''} alt={products.items[0]?.name ?? 'Atelýam'} /></div></div></section>
        <div className="overview-columns"><section><div className="section-heading"><div><span className="section-lead">{t('productSelection')}</span><h2>{t('pendingProducts')}</h2></div><button className="text-button" onClick={() => setSection('products')}>{t('allProducts')} <ArrowRight size={17} /></button></div>{products.items.length ? <div className="preview-list">{products.items.slice(0, 3).map((item) => <button className="preview-item" key={item.id} onClick={() => setSelection({ kind: 'product', item })}><Photo src={item.image} alt={item.name} /><span><strong>{item.name}</strong><small>{item.category} · {item.owner}</small></span><ChevronRight size={18} /></button>)}</div> : <div className="empty"><Check size={22} /><strong>{t('productsClear')}</strong><span>{t('productsClearHint')}</span></div>}</section><section><div className="section-heading"><div><span className="section-lead">{t('newAteliers')}</span><h2>{t('businessApplications')}</h2></div><button className="text-button" onClick={() => setSection('businesses')}>{t('allBusinesses')} <ArrowRight size={17} /></button></div>{businesses.items.length ? <div className="preview-list">{businesses.items.slice(0, 3).map((item) => <button className="preview-item" key={item.id} onClick={() => setSelection({ kind: 'business', item })}><BusinessLogo item={item} preview /><span><strong>{item.name || item.owner}</strong><small>{item.owner} · {formatDate(item.created)}</small></span><ChevronRight size={18} /></button>)}</div> : <div className="empty"><Check size={22} /><strong>{t('businessesClear')}</strong><span>{t('businessesClearHint')}</span></div>}</section></div>
      </div>}

      {section === 'homeContent' && <HomeContentPage editable={user.superuser} />}
      {section === 'discoveryFeed' && <DiscoveryFeedPage editable={user.superuser} />}
      {section === 'productCategories' && <ProductCategoriesPage editable={user.superuser} />}

      {section === 'products' && <div className="page list-page otp-page product-page"><div className="list-controls"><div className="tabs otp-tabs product-tabs" role="group" aria-label={t('products')}>{(['pending', 'approved', 'rejected', 'all'] as ProductState[]).map((state) => <button key={state} aria-pressed={productState === state} className={productState === state ? 'selected' : ''} onClick={() => { setProductState(state); setProductPage(1) }}>{t(state === 'pending' ? 'inReview' : state === 'approved' ? 'live' : state === 'rejected' ? 'rejected' : 'all')}{products.statusCounts?.[state] !== undefined && <span className="tab-count">{formatNumber(products.statusCounts[state] ?? 0)}</span>}</button>)}</div><div className="private-search"><label className="search-field"><Search size={18} /><input value={search} onChange={(event) => setSearch(event.target.value)} placeholder={t('loadedProductSearch')} aria-label={t('loadedProductSearch')} /></label></div></div><div ref={productTableRef} className="table-wrap otp-table"><table><thead><tr><SortTh label={t('product')} field="name" sort={productSort} onSort={toggleProductSort} /><SortTh label={t('category')} field="category" sort={productSort} onSort={toggleProductSort} /><SortTh label={t('maker')} field="owner" sort={productSort} onSort={toggleProductSort} /><SortTh label={t('price')} field="price" sort={productSort} onSort={toggleProductSort} /><SortTh label={t('status')} field="status" sort={productSort} onSort={toggleProductSort} /><th aria-label={t('open')} /></tr></thead><tbody>{sortedProducts.map((item) => <tr key={item.id} onClick={() => setSelection({ kind: 'product', item })} tabIndex={0} onKeyDown={(event) => { if (event.key === 'Enter') setSelection({ kind: 'product', item }) }}><td><div className="item-cell"><Photo src={item.image} alt="" /><span><strong>{item.name}</strong><small>#{item.id} · {formatDate(item.created)}</small></span></div></td><td>{item.category}</td><td>{item.owner}</td><td className="price-cell">{item.price} TMT</td><td><Status value={item.rejected ? 'rejected' : item.pending ? 'pending' : 'approved'} /></td><td><ChevronRight size={17} /></td></tr>)}</tbody></table>{!loading && !sortedProducts.length && <div className="table-empty">{t('productEmpty')}</div>}</div>{!loading && products.totalCount !== undefined && <Pagination page={productPage} total={products.totalCount} pageSize={30} onPage={goProductPage} />}</div>}

      {section === 'businesses' && <div className="page list-page otp-page business-page"><div className="list-controls"><div className="tabs otp-tabs" role="group" aria-label={t('businesses')}>{(['pending', 'active', 'inactive', 'all'] as BusinessState[]).map((state) => <button key={state} aria-pressed={businessState === state} className={businessState === state ? 'selected' : ''} onClick={() => { setBusinessState(state); setBusinessPage(1) }}>{t(state === 'pending' ? 'inReview' : state === 'active' ? 'active' : state === 'inactive' ? 'inactive' : 'all')}{businesses.statusCounts && <span className="tab-count">{formatNumber(businesses.statusCounts[state] ?? 0)}</span>}</button>)}</div><div className="private-search"><label className="search-field"><Search size={18} /><input value={businessSearch} onChange={(event) => setBusinessSearch(event.target.value)} placeholder={t('loadedBusinessSearch')} aria-label={t('loadedBusinessSearch')} /></label></div></div><div ref={businessTableRef} className="table-wrap otp-table"><table><thead><tr><SortTh label={t('business')} field="name" sort={businessSort} onSort={toggleBusinessSort} /><SortTh label={t('accountOwner')} field="owner" sort={businessSort} onSort={toggleBusinessSort} /><SortTh label={t('product')} field="products" sort={businessSort} onSort={toggleBusinessSort} /><SortTh label={t('application')} field="created" sort={businessSort} onSort={toggleBusinessSort} /><SortTh label={t('status')} field="status" sort={businessSort} onSort={toggleBusinessSort} /><th aria-label={t('open')} /></tr></thead><tbody>{sortedBusinesses.map((item) => <tr key={item.id} onClick={() => setSelection({ kind: 'business', item })} tabIndex={0} onKeyDown={(event) => { if (event.key === 'Enter') setSelection({ kind: 'business', item }) }}><td><div className="item-cell"><BusinessLogo item={item} /><span><strong>{item.name || item.owner}</strong><small>#{item.id}</small></span></div></td><td>{item.owner}</td><td>{formatNumber(item.productCount)}</td><td>{formatDate(item.created)}</td><td><Status value={item.status} /></td><td><ChevronRight size={17} /></td></tr>)}</tbody></table>{!loading && !sortedBusinesses.length && <div className="table-empty">{t('businessEmpty')}</div>}</div>{!loading && businesses.totalCount !== undefined && <Pagination page={businessPage} total={businesses.totalCount} pageSize={30} onPage={goBusinessPage} />}</div>}

      {section === 'users' && user.superuser && <UsersPage />}
      {section === 'otps' && user.superuser && <OtpsPage />}
      {section === 'adminAccounts' && <AdminAccountsPage currentUser={user} onSignedOut={() => setUser(null)} />}
      {section === 'activity' && <div className="page list-page otp-page activity-page">
        <div className="list-controls activity-band"><div className="pc-stats"><span className="pc-stat"><Activity size={16} /><strong>{formatNumber(events.totalCount ?? events.items.length)}</strong>{t('activity')}</span></div></div>
        <div ref={eventListRef} className="activity-body">
          {events.items.length ? groupEventsByDay(events.items).map((group) => <section key={group.day} className="activity-day">
            <h3 className="activity-day-title">{formatDate(group.items[0].created)}<span>{group.items.length}</span></h3>
            <div className="activity-timeline">{group.items.map((item) => {
              const kind = item.targetKind === 'admin_account' ? 'password' : item.action === 'reject' ? 'reject' : 'approve'
              const Icon = kind === 'password' ? KeyRound : kind === 'reject' ? X : Check
              const label = kind === 'password' ? t(item.action === 'remove' ? 'adminRemovedEvent' : 'adminPasswordEvent', { id: item.targetId }) : t(kind === 'reject' ? 'rejectedEvent' : 'approvedEvent', { kind: t(item.targetKind === 'product' ? 'product' : 'business'), id: item.targetId })
              return <article key={item.id} className={`activity-event activity-${kind}`}>
                <span className="activity-event-icon"><Icon size={18} strokeWidth={2.2} /></span>
                <div className="activity-event-main"><strong>{label}</strong><span className="activity-event-actor"><span className="activity-actor-avatar">{initials(item.actor)}</span>{item.actor}</span></div>
                <time className="activity-event-time" dateTime={item.created}>{new Date(item.created).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}</time>
              </article>
            })}</div>
          </section>) : <div className="empty activity-empty"><Activity size={25} /><strong>{t('noActivity')}</strong><span>{t('activityEmpty')}</span></div>}
        </div>
        {!loading && events.totalCount !== undefined && <Pagination page={eventPage} total={events.totalCount} pageSize={30} onPage={goEventPage} />}
      </div>}

      {loading && !overview && <div className="loading-overlay">{t('loading')}</div>}
    </main>
    {selection && <Detail key={`${selection.kind}-${selection.item.id}`} selection={selection} onClose={() => setSelection(null)} onApprove={approve} onReject={reject} onModerateProduct={moderateBusinessProduct} approving={working} superuser={user.superuser} />}
  </div>
}
