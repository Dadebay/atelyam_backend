import { useEffect, useState, type FormEvent } from 'react'
import { Check, Search, Shuffle, Store, TrendingUp } from 'lucide-react'
import { mediaUrl, request, type DiscoveryMode, type DiscoverySettings, type HomeTarget } from './api'
import { useI18n } from './i18n'
import './discovery-feed.css'

const modes: DiscoveryMode[] = ['random', 'only', 'boost']

export function DiscoveryFeedPage({ editable }: { editable: boolean }) {
  const { t, formatDateTime } = useI18n()
  const [mode, setMode] = useState<DiscoveryMode>('random')
  const [business, setBusiness] = useState<HomeTarget | null>(null)
  const [query, setQuery] = useState('')
  const [matches, setMatches] = useState<HomeTarget[]>([])
  const [expiresAt, setExpiresAt] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [searching, setSearching] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [saved, setSaved] = useState(false)

  useEffect(() => {
    request<DiscoverySettings>('/discovery').then((item) => {
      setMode(item.mode)
      setBusiness(item.businessId ? { id: item.businessId, name: item.businessName, image: '', owner: '', productCount: item.productCount } : null)
      setExpiresAt(item.expiresAt)
    }).catch(() => setError(t('loadError'))).finally(() => setLoading(false))
  }, [t])

  async function searchBusinesses(event: FormEvent) {
    event.preventDefault()
    setSearching(true); setError(''); setSaved(false)
    try {
      const result = await request<{ items: HomeTarget[] }>(`/home/targets?type=business&query=${encodeURIComponent(query.trim())}`)
      setMatches(result.items.filter((item) => (item.productCount ?? 0) > 0))
    } catch { setError(t('loadError')) } finally { setSearching(false) }
  }

  async function save() {
    if (mode !== 'random' && !business) { setError(t('discoverySelectBusiness')); return }
    setSaving(true); setError(''); setSaved(false)
    try {
      const item = await request<DiscoverySettings>('/discovery', { method: 'PUT', body: JSON.stringify({ mode, businessId: mode === 'random' ? 0 : business!.id }) })
      setMode(item.mode)
      setBusiness(item.businessId ? { id: item.businessId, name: item.businessName, image: business?.image ?? '', owner: business?.owner ?? '', productCount: item.productCount } : null)
      setExpiresAt(item.expiresAt)
      setSaved(true)
    } catch (cause) { setError(cause instanceof Error ? cause.message : t('discoverySaveError')) } finally { setSaving(false) }
  }

  const expiry = expiresAt ? formatDateTime(expiresAt) : null
  const modeMeta = {
    random: { icon: Shuffle, label: 'discoveryRandom', hint: 'discoveryRandomHint' },
    only: { icon: Store, label: 'discoveryOnly', hint: 'discoveryOnlyHint' },
    boost: { icon: TrendingUp, label: 'discoveryBoost', hint: 'discoveryBoostHint' },
  } as const
  const active = modeMeta[mode]
  const ActiveIcon = active.icon
  return <div className="page list-page otp-page discovery-page">
    <div className="list-controls discovery-band">
      <div className="tabs otp-tabs discovery-tabs" role="tablist" aria-label={t('discoveryFeed')}>{modes.map((option) => { const Icon = modeMeta[option].icon; return <button type="button" role="tab" key={option} aria-selected={mode === option} aria-pressed={mode === option} className={mode === option ? 'selected' : ''} disabled={!editable || saving} onClick={() => { setMode(option); setSaved(false); setError('') }}><Icon size={16} />{t(modeMeta[option].label)}</button> })}</div>
      {editable && <div className="discovery-band-actions">{saved && <span className="discovery-saved" role="status"><Check size={15} />{t('discoverySaved')}</span>}<button className="primary-button discovery-save" onClick={() => void save()} disabled={saving || loading || (mode !== 'random' && !business)}>{t(saving ? 'saving' : 'homeSave')}<Check size={17} /></button></div>}
    </div>
    <div className="discovery-body">
      {loading ? <p>{t('loading')}</p> : <>
        <section className="discovery-info-card">
          <span className="discovery-info-icon"><ActiveIcon size={24} /></span>
          <div><h2>{t(active.label)}</h2><p>{t(active.hint)}</p></div>
        </section>
        {mode !== 'random' && <section className="discovery-business-card">
          <h2>{t('discoveryBusiness')}</h2>
          {business ? <div className="discovery-chosen"><span className="discovery-avatar">{business.image ? <img src={mediaUrl(business.image)} alt="" /> : <Store size={22} />}</span><span><strong>{business.name}</strong><small>#{business.id} · {t('discoveryPublishedCount', { count: business.productCount ?? 0 })}</small></span><Check size={20} /></div> : <p className="discovery-hint">{t('discoverySelectBusiness')}</p>}
          {editable && <>
            <form className="discovery-search" onSubmit={(event) => void searchBusinesses(event)}><label className="search-field"><Search size={18} /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t('loadedBusinessSearch')} aria-label={t('loadedBusinessSearch')} /></label><button className="search-submit" disabled={searching} type="submit">{t('search')}</button></form>
            {matches.length > 0 && <div className="discovery-results">{matches.map((item) => <button type="button" key={item.id} className={business?.id === item.id ? 'selected' : ''} onClick={() => { setBusiness(item); setMatches([]); setSaved(false) }}>{item.image ? <img src={mediaUrl(item.image)} alt="" /> : <span className="discovery-avatar"><Store size={19} /></span>}<span><strong>{item.name || item.owner}</strong><small>#{item.id} · {t('discoveryPublishedCount', { count: item.productCount ?? 0 })}</small></span><Check size={17} /></button>)}</div>}
          </>}
        </section>}
        {expiry && mode !== 'random' && <p className="discovery-expiry">{t('discoveryTodayHint')} · {t('discoveryEndsAt')}: {expiry}</p>}
        {mode !== 'random' && !expiry && <p className="discovery-expiry">{t('discoveryTodayHint')}</p>}
        {error && <p className="home-inline-error" role="alert">{error}</p>}
      </>}
    </div>
  </div>
}
