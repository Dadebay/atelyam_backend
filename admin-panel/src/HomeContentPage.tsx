import { useEffect, useState, type FormEvent } from 'react'
import { ArrowDown, ArrowUp, Check, Image as ImageIcon, ImagePlus, LayoutGrid, Pencil, Plus, Search, Star, X } from 'lucide-react'
import { mediaUrl, request, type Business, type HomeBanner, type HomeBusiness, type HomeCategory, type HomeCategoryProduct, type HomeContent, type HomeTarget, type ListResponse } from './api'
import { useI18n } from './i18n'
import './home-content.css'

function ImagePicker({ image, onChange, replace, disabled }: { image: File | null; onChange: (file: File | null) => void; replace: boolean; disabled: boolean }) {
  const { t } = useI18n()
  return <label className="home-file">
    <span className="home-file-btn"><ImagePlus size={16} />{t(replace ? 'homeReplaceImage' : 'homeChooseImage')}</span>
    <input type="file" accept="image/png,image/jpeg,image/webp" onChange={(event) => onChange(event.target.files?.[0] ?? null)} disabled={disabled} />
    {image && <span className="home-file-name">{image.name}</span>}
  </label>
}

function Toggle({ checked, onChange, disabled }: { checked: boolean; onChange: (value: boolean) => void; disabled: boolean }) {
  const { t } = useI18n()
  return <label className="home-check"><input type="checkbox" checked={checked} onChange={(event) => onChange(event.target.checked)} disabled={disabled} />{t('homeShowOnApp')}</label>
}

function BannerForm({ item, onSaved, editable }: { item?: HomeBanner; onSaved: () => Promise<void>; editable: boolean }) {
  const { t } = useI18n()
  const [description, setDescription] = useState(item?.description ?? '')
  const [place, setPlace] = useState(item?.place ?? 0)
  const [visible, setVisible] = useState(item?.visible ?? true)
  const [image, setImage] = useState<File | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [targetType, setTargetType] = useState<'none' | 'product' | 'business'>(item?.targetType ?? 'none')
  const [target, setTarget] = useState<HomeTarget | null>(item?.targetId ? { id: item.targetId, name: item.targetName, owner: '', image: '' } : null)
  const [targetQuery, setTargetQuery] = useState('')
  const [targetResults, setTargetResults] = useState<HomeTarget[]>([])
  const [targetLoading, setTargetLoading] = useState(false)
  const preview = image ? URL.createObjectURL(image) : item?.image ? mediaUrl(item.image) : ''
  async function searchTargets() {
    if (targetType === 'none') return
    setTargetLoading(true); setError('')
    try {
      const result = await request<{ items: HomeTarget[] }>(`/home/targets?type=${targetType}&query=${encodeURIComponent(targetQuery.trim())}`)
      setTargetResults(result.items)
    } catch { setError(t('loadError')) } finally { setTargetLoading(false) }
  }
  async function save(event: FormEvent) {
    event.preventDefault()
    if (!item && !image) { setError(t('homeImageRequired')); return }
    if (targetType !== 'none' && !target) { setError(t('homeTargetRequired')); return }
    const form = new FormData()
    form.set('description', description)
    form.set('targetType', targetType)
    form.set('targetId', targetType === 'none' ? '' : String(target!.id))
    if (item) { form.set('place', String(place)); form.set('visible', String(visible)) }
    if (image) form.set('image', image)
    setBusy(true); setError('')
    try {
      await request(item ? `/home/banners/${item.id}` : '/home/banners', { method: item ? 'PUT' : 'POST', body: form })
      setImage(null)
      await onSaved()
    } catch { setError(t('homeSaveError')) } finally { setBusy(false) }
  }
  return <form className="home-banner-card" onSubmit={(event) => void save(event)}>
    <div className="home-banner-media">
      {preview ? <img src={preview} alt="" /> : <span className="home-banner-empty"><ImageIcon size={34} /></span>}
      <div className="home-banner-badges">
        <span className="home-banner-title">{item ? `${t('homeBanner')} #${item.id}` : t('homeAddBanner')}</span>
        {item && <span className={visible ? 'home-visible' : 'home-hidden'}>{t(visible ? 'homeShown' : 'homeHidden')}</span>}
      </div>
    </div>
    <div className="home-banner-body">
      <label>{t('homeDescription')}<input value={description} maxLength={2000} onChange={(event) => setDescription(event.target.value)} disabled={!editable || busy} /></label>
      <div className="home-target-picker">
        <label>{t('homeBannerOpens')}<select value={targetType} onChange={(event) => { setTargetType(event.target.value as 'none' | 'product' | 'business'); setTarget(null); setTargetResults([]); setTargetQuery('') }} disabled={!editable || busy}>
          <option value="none">{t('homeTargetDetails')}</option><option value="product">{t('homeTargetProduct')}</option><option value="business">{t('homeTargetBusiness')}</option>
        </select></label>
        {targetType !== 'none' && <>
          {target && <div className="home-target-selected"><Check size={15} /><span>{target.name} <small>#{target.id}</small></span><button type="button" onClick={() => setTarget(null)} disabled={!editable || busy} aria-label={t('homeRemove')}><X size={15} /></button></div>}
          {editable && <div className="home-target-search"><input value={targetQuery} onChange={(event) => setTargetQuery(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter') { event.preventDefault(); void searchTargets() } }} placeholder={t('homeTargetSearch')} aria-label={t('homeTargetSearch')} /><button type="button" onClick={() => void searchTargets()} disabled={targetLoading || busy}><Search size={16} />{t('search')}</button></div>}
          {targetResults.length > 0 && <div className="home-target-results">{targetResults.map((result) => <button type="button" key={result.id} onClick={() => { setTarget(result); setTargetResults([]) }}><span className="home-target-thumb">{result.image ? <img src={mediaUrl(result.image)} alt="" /> : <ImageIcon size={18} />}</span><span><strong>{result.name}</strong><small>#{result.id} · {result.owner}</small></span></button>)}</div>}
        </>}
      </div>
      <div className="home-banner-row">
        {item && <label className="home-order">{t('homePosition')}<input type="number" min="0" max="10000" value={place} onChange={(event) => setPlace(Number(event.target.value))} disabled={!editable || busy} /></label>}
        {item && <Toggle checked={visible} onChange={setVisible} disabled={!editable || busy} />}
      </div>
      {error && <p className="home-inline-error" role="alert">{error}</p>}
    </div>
    {editable && <div className="home-banner-footer">
      <ImagePicker image={image} onChange={setImage} replace={Boolean(item)} disabled={busy} />
      <button className="primary-button" disabled={busy} type="submit">{t(busy ? 'saving' : item ? 'homeSave' : 'homeAdd')}<Check size={16} /></button>
    </div>}
  </form>
}

function CategoryForm({ item, onSaved, editable }: { item?: HomeCategory; onSaved: () => Promise<void>; editable: boolean }) {
  const { t } = useI18n()
  const [name, setName] = useState(item?.name ?? '')
  const [translations, setTranslations] = useState({ nameEn: item?.nameEn ?? '', nameRu: item?.nameRu ?? '', nameCh: item?.nameCh ?? '', nameUz: item?.nameUz ?? '', nameTr: item?.nameTr ?? '' })
  const [place, setPlace] = useState(item?.place ?? 0)
  const [visible, setVisible] = useState(item?.visible ?? true)
  const [image, setImage] = useState<File | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const preview = image ? URL.createObjectURL(image) : item?.image ? mediaUrl(item.image) : ''
  async function save(event: FormEvent) {
    event.preventDefault()
    if (!item && !image) { setError(t('homeImageRequired')); return }
    const form = new FormData()
    form.set('name', name)
    for (const [key, value] of Object.entries(translations)) form.set(key, value)
    if (item) { form.set('place', String(place)); form.set('visible', String(visible)) }
    if (image) form.set('image', image)
    setBusy(true); setError('')
    try {
      await request(item ? `/home/categories/${item.id}` : '/home/categories', { method: item ? 'PUT' : 'POST', body: form })
      setImage(null)
      await onSaved()
    } catch { setError(t('homeSaveError')) } finally { setBusy(false) }
  }
  return <form className="home-cat-form" onSubmit={(event) => void save(event)}>
    <div className="home-cat-media">
      <div className="home-cat-preview">{preview ? <img src={preview} alt="" /> : <ImageIcon size={34} />}</div>
      <ImagePicker image={image} onChange={setImage} replace={Boolean(item)} disabled={!editable || busy} />
    </div>
    <div className="home-cat-fields">
      <label>{t('homeCategoryName')}<input value={name} maxLength={255} required onChange={(event) => setName(event.target.value)} disabled={!editable || busy} /></label>
      <div className="home-translation-grid">{(['nameEn', 'nameRu', 'nameCh', 'nameUz', 'nameTr'] as const).map((field) => <label key={field}>{field.slice(4).toUpperCase()}<input value={translations[field]} maxLength={255} onChange={(event) => setTranslations((current) => ({ ...current, [field]: event.target.value }))} disabled={!editable || busy} /></label>)}</div>
      {item && <div className="home-banner-row">
        <label className="home-order">{t('homePosition')}<input type="number" min="0" max="10000" value={place} onChange={(event) => setPlace(Number(event.target.value))} disabled={!editable || busy} /></label>
        <Toggle checked={visible} onChange={setVisible} disabled={!editable || busy} />
      </div>}
      {error && <p className="home-inline-error" role="alert">{error}</p>}
    </div>
    {editable && <div className="home-cat-footer"><button className="primary-button" disabled={busy} type="submit">{t(busy ? 'saving' : item ? 'homeSave' : 'homeAdd')}<Check size={16} /></button></div>}
  </form>
}

export function CategoryProducts({ category, editable, kind = 'business', onChanged }: { category: { id: number }; editable: boolean; kind?: 'business' | 'product'; onChanged?: () => Promise<void> }) {
  const { t } = useI18n()
  const base = kind === 'product' ? `/product-categories/${category.id}` : `/home/categories/${category.id}`
  const [products, setProducts] = useState<HomeCategoryProduct[]>([])
  const [total, setTotal] = useState(0)
  const [hasMore, setHasMore] = useState(false)
  const [query, setQuery] = useState('')
  const [draftQuery, setDraftQuery] = useState('')
  const [addQuery, setAddQuery] = useState('')
  const [candidates, setCandidates] = useState<HomeTarget[]>([])
  const [loading, setLoading] = useState(true)
  const [busyId, setBusyId] = useState<number | null>(null)
  const [confirmRemoveId, setConfirmRemoveId] = useState<number | null>(null)
  const [error, setError] = useState('')

  async function load(search: string, offset = 0) {
    setLoading(true); setError('')
    try {
      const data = await request<ListResponse<HomeCategoryProduct>>(`${base}/products?query=${encodeURIComponent(search)}&offset=${offset}&limit=30`)
      setProducts((current) => offset ? [...current, ...data.items] : data.items)
      setTotal(data.totalCount ?? 0)
      setHasMore(data.hasMore)
    } catch { setError(t('loadError')) } finally { setLoading(false) }
  }
  useEffect(() => { void load('', 0) }, [category.id, kind])
  async function searchCandidates(event: FormEvent) {
    event.preventDefault(); setError('')
    try {
      const path = kind === 'product' ? `/product-categories/candidates?exclude=${category.id}&query=${encodeURIComponent(addQuery.trim())}` : `/home/targets?type=product&scope=category&excludeCategory=${category.id}&query=${encodeURIComponent(addQuery.trim())}`
      const data = await request<{ items: HomeTarget[] }>(path)
      setCandidates(data.items)
    } catch { setError(t('loadError')) }
  }
  async function addProduct(product: HomeTarget) {
    setBusyId(product.id); setError('')
    try {
      await request(`${base}/products/${product.id}`, { method: 'PUT' })
      setCandidates((current) => current.filter((item) => item.id !== product.id))
      await load(query, 0)
      await onChanged?.()
    } catch { setError(t('homeSaveError')) } finally { setBusyId(null) }
  }
  async function removeProduct(productId: number) {
    setBusyId(productId); setError('')
    try {
      await request(`${base}/products/${productId}`, { method: 'DELETE' })
      setConfirmRemoveId(null)
      await load(query, 0)
      await onChanged?.()
    } catch { setError(t('homeSaveError')) } finally { setBusyId(null) }
  }
  return <section className="home-cat-products">
    <div className="home-cat-products-head"><h3>{t('homeCategoryProducts')} <span className="tab-count">{total}</span></h3><p>{t('homeCategoryProductsHint')}</p></div>
    <form className="home-cat-product-search" onSubmit={(event) => { event.preventDefault(); setQuery(draftQuery.trim()); void load(draftQuery.trim(), 0) }}><input value={draftQuery} onChange={(event) => setDraftQuery(event.target.value)} placeholder={t('homeProductSearch')} aria-label={t('homeProductSearch')} /><button type="submit"><Search size={16} />{t('search')}</button></form>
    <div className="home-cat-product-list">{products.map((product) => <div className="home-cat-product" key={product.id}><span className="home-target-thumb">{product.image ? <img src={mediaUrl(product.image)} alt="" /> : <ImageIcon size={19} />}</span><span className="home-cat-product-name"><strong>{product.name}</strong><small>#{product.id} · {product.owner} · {t(product.status === 'approved' ? 'live' : product.status === 'pending' ? 'inReview' : 'rejected')}</small></span>{editable && (confirmRemoveId === product.id ? <span className="home-cat-remove-confirm"><button type="button" onClick={() => setConfirmRemoveId(null)}>{t('cancel')}</button><button type="button" disabled={busyId === product.id} onClick={() => void removeProduct(product.id)}>{t('homeConfirmRemove')}</button></span> : <button type="button" className="home-cat-remove" title={t('homeRemoveFromCategory')} aria-label={`${t('homeRemoveFromCategory')}: ${product.name}`} onClick={() => setConfirmRemoveId(product.id)}><X size={16} /></button>)}</div>)}</div>
    {!loading && products.length === 0 && <p className="home-empty">{t('homeCategoryProductsEmpty')}</p>}
    {hasMore && <button type="button" className="home-more-button" disabled={loading} onClick={() => void load(query, products.length)}>{t('homeMoreProducts')}</button>}
    {editable && <div className="home-cat-add-products"><h4>{t('homeAddProduct')}</h4><p>{t('homeMoveProductHint')}</p><form className="home-cat-product-search" onSubmit={(event) => void searchCandidates(event)}><input value={addQuery} onChange={(event) => setAddQuery(event.target.value)} placeholder={t('homeProductSearch')} aria-label={t('homeAddProduct')} /><button type="submit"><Search size={16} />{t('search')}</button></form><div className="home-cat-product-list">{candidates.map((product) => <div className="home-cat-product" key={product.id}><span className="home-target-thumb">{product.image ? <img src={mediaUrl(product.image)} alt="" /> : <ImageIcon size={19} />}</span><span className="home-cat-product-name"><strong>{product.name}</strong><small>#{product.id} · {product.owner} · {product.categoryName || t('homeUncategorized')} · {t(product.status === 'approved' ? 'live' : product.status === 'pending' ? 'inReview' : 'rejected')}</small></span><button type="button" className="home-add-button" disabled={busyId === product.id} onClick={() => void addProduct(product)}><Plus size={15} />{t('homeSelect')}</button></div>)}</div></div>}
    {error && <p className="home-inline-error" role="alert">{error}</p>}
  </section>
}

function CategoryModal({ item, editable, onClose, onSaved }: { item?: HomeCategory; editable: boolean; onClose: () => void; onSaved: () => Promise<void> }) {
  const { t } = useI18n()
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape') onClose() }
    document.addEventListener('keydown', onKey)
    const previous = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => { document.removeEventListener('keydown', onKey); document.body.style.overflow = previous }
  }, [onClose])
  return <div className="modal-layer" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) onClose() }}>
    <div className="user-modal home-cat-modal" role="dialog" aria-modal="true" aria-label={item ? item.name : t('homeAddCategory')}>
      <header className="home-cat-modal-head">
        <div><h2>{item ? item.name : t('homeAddCategory')}</h2>{item && <p>#{item.id} · {t('homePosition')} {item.place}</p>}</div>
        <button className="user-modal-close" onClick={onClose} aria-label={t('close')}><X size={20} /></button>
      </header>
      <div className="home-cat-scroll">
        <CategoryForm item={item} editable={editable} onSaved={async () => { await onSaved(); onClose() }} />
        {item && <CategoryProducts category={item} editable={editable} />}
      </div>
    </div>
  </div>
}

export function HomeContentPage({ editable }: { editable: boolean }) {
  const { t } = useI18n()
  const [content, setContent] = useState<HomeContent | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [showNewBanner, setShowNewBanner] = useState(false)
  const [categoryModal, setCategoryModal] = useState<HomeCategory | 'new' | null>(null)
  const [search, setSearch] = useState('')
  const [matches, setMatches] = useState<Business[] | null>(null)
  const [searching, setSearching] = useState(false)
  const [workingId, setWorkingId] = useState<number | null>(null)
  const [tab, setTab] = useState<'banners' | 'categories' | 'featured'>('banners')

  async function reload() {
    const value = await request<HomeContent>('/home')
    setContent(value)
  }
  useEffect(() => {
    let current = true
    request<HomeContent>('/home').then((value) => { if (current) setContent(value) }).catch(() => { if (current) setError(t('loadError')) }).finally(() => { if (current) setLoading(false) })
    return () => { current = false }
  }, [])
  async function searchBusinesses(event: FormEvent) {
    event.preventDefault()
    setSearching(true); setError('')
    try {
      const result = await request<ListResponse<Business>>(`/businesses?state=active&query=${encodeURIComponent(search.trim())}&limit=30`)
      setMatches(result.items)
    } catch { setError(t('loadError')) } finally { setSearching(false) }
  }
  async function setFeatured(id: number, featured: boolean) {
    setWorkingId(id); setError('')
    try {
      await request(`/home/businesses/${id}/feature`, { method: 'POST', body: JSON.stringify({ featured }) })
      await reload()
      setMatches((items) => items?.map((item) => item.id === id ? { ...item, popular: featured } : item) ?? null)
    } catch { setError(t('homeSaveError')) } finally { setWorkingId(null) }
  }
  async function moveFeatured(index: number, change: number) {
    if (!content) return
    const ordered = [...content.featuredBusinesses]
    const next = index + change
    if (next < 0 || next >= ordered.length) return
    ;[ordered[index], ordered[next]] = [ordered[next], ordered[index]]
    setWorkingId(ordered[next].id); setError('')
    try {
      await request('/home/featured/order', { method: 'PUT', body: JSON.stringify({ ids: ordered.map((item) => item.id) }) })
      await reload()
    } catch { setError(t('homeSaveError')) } finally { setWorkingId(null) }
  }
  const selected = new Set(content?.featuredBusinesses.map((item) => item.id) ?? [])
  const tabs = [
    { key: 'banners' as const, label: t('homeTabBanners'), icon: ImageIcon, count: content?.banners.length },
    { key: 'categories' as const, label: t('homeTabCategories'), icon: LayoutGrid, count: content?.categories.length },
    { key: 'featured' as const, label: t('homeTabFeatured'), icon: Star, count: content?.featuredBusinesses.length },
  ]
  const BusinessThumb = ({ item }: { item: { image: string } }) => <span className="home-category-thumb">{item.image ? <img src={mediaUrl(item.image)} alt="" /> : <Star size={20} />}</span>
  return <div className="page list-page otp-page home-content-page">
    <div className="list-controls home-tabs-band">
      <div className="tabs otp-tabs home-tabs" role="tablist" aria-label={t('homeContent')}>{tabs.map((item) => <button key={item.key} role="tab" aria-selected={tab === item.key} className={tab === item.key ? 'selected' : ''} onClick={() => setTab(item.key)}><item.icon size={16} />{item.label}{item.count !== undefined && <span className="tab-count">{item.count}</span>}</button>)}</div>
      {editable && tab === 'banners' && <button className="primary-button home-band-action" onClick={() => setShowNewBanner((value) => !value)}><Plus size={17} />{t('homeAddBanner')}</button>}
      {editable && tab === 'categories' && <button className="primary-button home-band-action" onClick={() => setCategoryModal('new')}><Plus size={17} />{t('homeAddCategory')}</button>}
      {editable && tab === 'featured' && <form className="private-search home-band-search" onSubmit={(event) => void searchBusinesses(event)}><label className="search-field"><Search size={18} /><input value={search} onChange={(event) => setSearch(event.target.value)} placeholder={t('loadedBusinessSearch')} aria-label={t('loadedBusinessSearch')} /></label><button className="search-submit" disabled={searching} type="submit">{t('search')}</button></form>}
    </div>
    <div className="home-content-body">
      {error && <p className="home-inline-error" role="alert">{error}</p>}
      {loading && <p>{t('loading')}</p>}
      {content && <>
        {tab === 'banners' && <section className="home-content-section">
          <div className="home-banner-grid">{showNewBanner && <BannerForm key="new-banner" editable={editable} onSaved={async () => { await reload(); setShowNewBanner(false) }} />}{content.banners.map((item) => <BannerForm key={item.id} item={item} editable={editable} onSaved={reload} />)}</div>
        </section>}
        {tab === 'categories' && <section className="home-content-section">
          <div className="home-category-grid">{content.categories.map((item) => <button type="button" key={item.id} className="home-category-card" onClick={() => setCategoryModal(item)}>
            <span className="home-category-cover">{item.image ? <img src={mediaUrl(item.image)} alt="" /> : <ImageIcon size={30} />}</span>
            <span className="home-category-info"><strong>{item.name}</strong><small>#{item.id} · {t('homePosition')} {item.place}</small></span>
            <span className={item.visible ? 'home-visible' : 'home-hidden'}>{t(item.visible ? 'homeShown' : 'homeHidden')}</span>
            <span className="home-category-edit" aria-hidden="true"><Pencil size={15} /></span>
          </button>)}</div>
        </section>}
        {tab === 'featured' && <section className="home-content-section">
          <div className="home-featured-grid">{content.featuredBusinesses.map((item: HomeBusiness, index) => <div key={item.id} className="home-featured-item"><span className="home-featured-rank">{index + 1}</span><BusinessThumb item={item} /><span className="home-featured-name"><strong>{item.name || item.owner}</strong><small>#{item.id}</small></span>{editable && <span className="home-featured-actions"><button title={t('homeMoveEarlier')} aria-label={`${t('homeMoveEarlier')}: ${item.name || item.owner}`} disabled={workingId !== null || index === 0} onClick={() => void moveFeatured(index, -1)}><ArrowUp size={16} /></button><button title={t('homeMoveLater')} aria-label={`${t('homeMoveLater')}: ${item.name || item.owner}`} disabled={workingId !== null || index === content.featuredBusinesses.length - 1} onClick={() => void moveFeatured(index, 1)}><ArrowDown size={16} /></button><button className="home-remove-button" title={t('homeRemove')} aria-label={`${t('homeRemove')}: ${item.name || item.owner}`} disabled={workingId !== null} onClick={() => void setFeatured(item.id, false)}><X size={16} /></button></span>}</div>)}</div>
          {!content.featuredBusinesses.length && <p className="home-empty">{t('homeFeaturedEmpty')}</p>}
          {editable && matches && <>
            <h3 className="home-results-title">{t('search')} <span className="tab-count">{matches.filter((item) => !selected.has(item.id)).length}</span></h3>
            <div className="home-featured-grid">{matches.filter((item) => !selected.has(item.id)).map((item) => <div key={item.id} className="home-featured-item"><BusinessThumb item={item} /><span className="home-featured-name"><strong>{item.name || item.owner}</strong><small>#{item.id}</small></span><button className="home-add-button" disabled={workingId === item.id} onClick={() => void setFeatured(item.id, true)}><Plus size={15} />{t('homeSelect')}</button></div>)}</div>
          </>}
        </section>}
      </>}
    </div>
    {categoryModal && <CategoryModal item={categoryModal === 'new' ? undefined : categoryModal} editable={editable} onClose={() => setCategoryModal(null)} onSaved={reload} />}
  </div>
}
