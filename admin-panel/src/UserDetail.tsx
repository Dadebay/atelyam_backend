import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Bell, Clock3, Eye, Package, Smartphone, X } from 'lucide-react'
import { mediaUrl, request, type AppUser, type BusinessProduct, type ListResponse, type UserInsights, type UserProduct } from './api'
import { useI18n } from './i18n'

function phoneLabel(username: string): string {
  return /^\d{8}$/.test(username) ? `+993 ${username}` : /^\d{9}$/.test(username) ? `+998 ${username}` : username
}

export function UserDetail({ user, onClose }: { user: AppUser; onClose: () => void }) {
  const { t, formatDateTime, formatNumber } = useI18n()
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  const [insights, setInsights] = useState<UserInsights | null>(null)
  const [insightsError, setInsightsError] = useState(false)
  const [ownedProducts, setOwnedProducts] = useState<ListResponse<BusinessProduct> | null>(null)
  const [ownedProductsLoading, setOwnedProductsLoading] = useState(true)
  const [ownedProductsError, setOwnedProductsError] = useState(false)
  const requestId = useRef(crypto.randomUUID())
  const minutes = Math.floor(user.totalSeconds / 60)
  const duration = minutes < 1 ? t('lessThanMinute') : `${formatNumber(Math.floor(minutes / 60))} ${t('hours')} ${formatNumber(minutes % 60)} ${t('minutes')}`

  useEffect(() => {
    let current = true
    request<UserInsights>(`/users/${user.id}/insights`).then((value) => { if (current) setInsights(value) })
      .catch(() => { if (current) setInsightsError(true) })
    return () => { current = false }
  }, [user.id])

  useEffect(() => {
    let current = true
    request<ListResponse<BusinessProduct>>(`/users/${user.id}/products`).then((result) => {
      if (current) setOwnedProducts(result)
    }).catch(() => {
      if (current) setOwnedProductsError(true)
    }).finally(() => {
      if (current) setOwnedProductsLoading(false)
    })
    return () => { current = false }
  }, [user.id])

  async function loadMoreOwnedProducts() {
    if (ownedProductsLoading || (!ownedProducts?.hasMore && !ownedProductsError)) return
    setOwnedProductsLoading(true)
    setOwnedProductsError(false)
    try {
      const next = await request<ListResponse<BusinessProduct>>(`/users/${user.id}/products?offset=${ownedProducts?.nextOffset ?? 0}`)
      setOwnedProducts({ ...next, items: [...(ownedProducts?.items ?? []), ...next.items] })
    } catch {
      setOwnedProductsError(true)
    } finally {
      setOwnedProductsLoading(false)
    }
  }

  function ProductRows({ items }: { items: UserProduct[] }) {
    if (!items.length) return <p className="insight-empty">{t('noProductActivity')}</p>
    return <div className="insight-products">{items.map((item) => <div className="insight-product" key={item.id}>
      {item.image ? <img src={mediaUrl(item.image)} alt="" loading="lazy" /> : <div className="insight-image-empty" />}
      <div><strong>{item.name}</strong><small>{item.category} · {t('viewCount', { count: formatNumber(item.viewCount) })}</small></div>
    </div>)}</div>
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!confirm) { setConfirm(true); return }
    setBusy(true)
    setMessage('')
    try {
      const result = await request<{ sent: number; failed: number }>(`/users/${user.id}/push`, {
        method: 'POST', body: JSON.stringify({ requestId: requestId.current, title, body }),
      })
      setMessage(t('pushResult', { sent: formatNumber(result.sent), failed: formatNumber(result.failed) }))
      setTitle('')
      setBody('')
      setConfirm(false)
      requestId.current = crypto.randomUUID()
    } catch {
      setMessage(t('pushError'))
    } finally {
      setBusy(false)
    }
  }

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape' && !busy) onClose() }
    document.addEventListener('keydown', onKey)
    const previous = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => { document.removeEventListener('keydown', onKey); document.body.style.overflow = previous }
  }, [busy, onClose])

  const accountLabel = user.superuser ? t('admin') : user.staff ? t('staff') : user.businessCount > 0 ? t('businessOwner') : t('member')
  const noDevice = user.deviceCount === 0

  return <div className="modal-layer" role="presentation" onMouseDown={(event) => { if (!busy && event.target === event.currentTarget) onClose() }}>
    <div className="user-modal" role="dialog" aria-modal="true" aria-label={t('userDetails')}>
      <header className="user-modal-head">
        <div className="user-modal-avatar">{(user.name || user.phone).slice(0, 1).toUpperCase()}</div>
        <div className="user-modal-title">
          <h2>{user.name || phoneLabel(user.phone)}</h2>
          <p>{phoneLabel(user.phone)}<span className="user-modal-id">#{user.id}</span></p>
          <div className="user-modal-badges">
            <span className="status status-active"><span className="status-dot" />{accountLabel}</span>
            <span className={`status ${user.active ? 'status-active' : 'status-inactive'}`}><span className="status-dot" />{t(user.active ? 'active' : 'inactive')}</span>
          </div>
        </div>
        <button className="user-modal-close" onClick={onClose} disabled={busy} aria-label={t('close')}><X size={20} /></button>
      </header>
      <div className="user-modal-body">
        <div className="user-modal-stats">
          <div><span><Clock3 size={15} /> {t('lastActive')}</span><strong>{user.lastSeen ? formatDateTime(user.lastSeen) : t('noActivityYet')}</strong></div>
          <div><span><Clock3 size={15} /> {t('totalAppTime')}</span><strong>{user.lastSeen ? duration : t('noActivityYet')}</strong></div>
          <div><span><Smartphone size={15} /> {t('registeredDevices')}</span><strong>{formatNumber(user.deviceCount)}</strong></div>
        </div>
        <div className="user-modal-columns">
          <section className="user-modal-card" aria-label={t('userDetails')}>
            <h3>{t('registeredDevices')}</h3>
            {insightsError ? <p className="insight-empty">{t('loadError')}</p> : !insights ? <p className="insight-empty">{t('loading')}</p> : insights.devices.length ?
              <div className="insight-devices">{insights.devices.map((device, index) => <div key={index}><Smartphone size={16} /><span><strong>{device.model || device.platform.toUpperCase() || t('unknownDevice')}</strong><small>{device.osVersion || device.platform.toUpperCase()}{device.registeredAt ? ` · ${t('deviceUpdated')}: ${formatDateTime(device.registeredAt)}` : ''}</small></span></div>)}</div>
              : <p className="insight-empty">{t('noDevice')}</p>}
            <div className="insight-highlights"><div><span>{t('favoriteCategory')}</span><strong>{insights?.favoriteCategory || '—'}</strong></div><div><span>{t('topViewedProduct')}</span><strong>{insights?.topViewed ? `${insights.topViewed.name} · ${t('viewCount', { count: formatNumber(insights.topViewed.viewCount) })}` : '—'}</strong></div></div>
            <h3>{t('likedProducts')}</h3><ProductRows items={insights?.favorites ?? []} />
            <h3>{t('recentlyViewed')}</h3><ProductRows items={insights?.recentlyViewed ?? []} />
          </section>
          <form className="user-modal-card push-form" onSubmit={submit}>
            <h3><Bell size={18} /> {t('sendPush')}</h3>
            {noDevice && <p className="push-note">{t('pushNoDevice')}</p>}
            <label htmlFor="push-title">{t('pushTitle')}</label>
            <input id="push-title" value={title} maxLength={100} required disabled={busy} onChange={(event) => { setTitle(event.target.value); setConfirm(false); requestId.current = crypto.randomUUID() }} />
            <label htmlFor="push-body">{t('pushBody')}</label>
            <textarea id="push-body" value={body} maxLength={500} required rows={5} disabled={busy} onChange={(event) => { setBody(event.target.value); setConfirm(false); requestId.current = crypto.randomUUID() }} />
            {confirm && <p className="push-confirm">{t('pushConfirm', { phone: phoneLabel(user.phone), devices: formatNumber(user.deviceCount) })}</p>}
            {message && <p className="push-message" role="status">{message}</p>}
            <button className="primary-button" type="submit" disabled={busy || noDevice}>{t(busy ? 'saving' : confirm ? 'sendNow' : 'preparePush')}</button>
          </form>
        </div>
        {(user.businessCount > 0 || (ownedProducts?.totalCount ?? 0) > 0) && <section className="user-modal-card user-owned-products" aria-label={t('businessProducts')}>
          <h3>{t('businessProducts')} {ownedProducts && <small>{t('productTotal', { count: formatNumber(ownedProducts.totalCount ?? 0) })}</small>}</h3>
          {ownedProducts?.items.length ? <div className="business-products-grid">{ownedProducts.items.map((item) => <article className="business-product-card" key={item.id}>
            {item.image ? <img src={mediaUrl(item.image)} alt={item.name} className="business-product-image" loading="lazy" /> : <div className="business-product-image photo-placeholder" aria-label={t('noImage')}><Package size={22} strokeWidth={1.5} /></div>}
            <div className="business-product-info"><strong title={item.name}>{item.name}</strong><small>{item.category}</small><div className="business-product-meta"><span><Eye size={14} aria-hidden="true" />{t('viewCount', { count: formatNumber(item.viewCount) })}</span><span className={`status ${item.pending ? 'status-pending' : 'status-active'}`}><span className="status-dot" />{t(item.pending ? 'inReview' : 'live')}</span></div></div>
          </article>)}</div> : !ownedProductsLoading && !ownedProductsError && <p className="business-products-empty">{t('businessProductsEmpty')}</p>}
          {ownedProductsLoading && <p className="business-products-message" role="status">{t('loading')}</p>}
          {ownedProductsError && <p className="business-products-message" role="alert">{t('loadError')}</p>}
          {(ownedProducts?.hasMore || ownedProductsError) && <button className="business-products-more" onClick={loadMoreOwnedProducts} disabled={ownedProductsLoading}>{t(ownedProductsError ? 'retry' : 'moreProducts')}</button>}
        </section>}
      </div>
    </div>
  </div>
}
