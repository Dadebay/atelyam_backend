import { useEffect, useState, type FormEvent } from 'react'
import { Check, Eye, EyeOff, Image as ImageIcon, ImagePlus, LayoutGrid, Package, Pencil, Plus, X } from 'lucide-react'
import { mediaUrl, request, type ProductCategory } from './api'
import { CategoryProducts } from './HomeContentPage'
import { useI18n } from './i18n'
import './product-categories.css'

function ProductCategoryModal({ item, editable, onClose, onSaved }: { item?: ProductCategory; editable: boolean; onClose: () => void; onSaved: () => Promise<void> }) {
  const { t } = useI18n()
  const [name, setName] = useState(item?.name ?? '')
  const [translations, setTranslations] = useState({ nameEn: item?.nameEn ?? '', nameRu: item?.nameRu ?? '', nameCh: item?.nameCh ?? '', nameUz: item?.nameUz ?? '', nameTr: item?.nameTr ?? '' })
  const [place, setPlace] = useState(item?.place ?? 0)
  const [visible, setVisible] = useState(item?.visible ?? true)
  const [image, setImage] = useState<File | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const preview = image ? URL.createObjectURL(image) : item?.image ? mediaUrl(item.image) : ''

  useEffect(() => {
    const previous = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape') onClose() }
    document.addEventListener('keydown', onKey)
    return () => { document.body.style.overflow = previous; document.removeEventListener('keydown', onKey) }
  }, [onClose])

  async function save(event: FormEvent) {
    event.preventDefault()
    if (!item && !image) { setError(t('homeImageRequired')); return }
    const form = new FormData()
    form.set('name', name.trim())
    for (const [field, value] of Object.entries(translations)) form.set(field, value.trim())
    if (item) { form.set('place', String(place)); form.set('visible', String(visible)) }
    if (image) form.set('image', image)
    setBusy(true); setError('')
    try {
      await request(item ? `/product-categories/${item.id}` : '/product-categories', { method: item ? 'PUT' : 'POST', body: form })
      await onSaved()
      onClose()
    } catch (cause) { setError(cause instanceof Error ? cause.message : t('homeSaveError')) } finally { setBusy(false) }
  }

  return <div className="modal-layer" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) onClose() }}>
    <div className="user-modal home-cat-modal" role="dialog" aria-modal="true" aria-label={item?.name ?? t('productCategoryAdd')}>
      <header className="home-cat-modal-head"><div><h2>{item?.name ?? t('productCategoryAdd')}</h2>{item && <p>#{item.id} · {t('homePosition')} {item.place} · {t('productCategoryPublished', { count: item.publishedCount })}</p>}</div><button className="user-modal-close" onClick={onClose} aria-label={t('close')}><X size={20} /></button></header>
      <div className="home-cat-scroll">
        <form className="home-cat-form" onSubmit={(event) => void save(event)}>
          <div className="home-cat-media"><div className="home-cat-preview">{preview ? <img src={preview} alt="" /> : <ImageIcon size={34} />}</div>{editable && <label className="product-category-file"><ImagePlus size={16} />{t(item ? 'homeReplaceImage' : 'homeChooseImage')}<input type="file" accept="image/png,image/jpeg,image/webp" onChange={(event) => setImage(event.target.files?.[0] ?? null)} disabled={busy} /></label>}{image && <small>{image.name}</small>}</div>
          <div className="home-cat-fields"><label>{t('homeCategoryName')}<input value={name} onChange={(event) => setName(event.target.value)} required maxLength={255} disabled={!editable || busy} /></label><div className="home-translation-grid">{(['nameEn', 'nameRu', 'nameCh', 'nameUz', 'nameTr'] as const).map((field) => <label key={field}>{field.slice(4).toUpperCase()}<input value={translations[field]} onChange={(event) => setTranslations((current) => ({ ...current, [field]: event.target.value }))} maxLength={255} disabled={!editable || busy} /></label>)}</div>{item && <div className="home-banner-row"><label className="home-order">{t('homePosition')}<input type="number" min="0" max="10000" value={place} onChange={(event) => setPlace(Number(event.target.value))} disabled={!editable || busy} /></label><label className="home-check"><input type="checkbox" checked={visible} onChange={(event) => setVisible(event.target.checked)} disabled={!editable || busy} />{t('productCategoryShow')}</label></div>}{error && <p className="home-inline-error" role="alert">{error}</p>}</div>
          {editable && <div className="home-cat-footer"><button className="primary-button" disabled={busy} type="submit">{t(busy ? 'saving' : item ? 'homeSave' : 'homeAdd')}<Check size={16} /></button></div>}
        </form>
        {item && <CategoryProducts category={item} editable={editable} kind="product" onChanged={onSaved} />}
      </div>
    </div>
  </div>
}

export function ProductCategoriesPage({ editable }: { editable: boolean }) {
  const { t } = useI18n()
  const [categories, setCategories] = useState<ProductCategory[]>([])
  const [selected, setSelected] = useState<ProductCategory | 'new' | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  async function load() {
    const data = await request<{ items: ProductCategory[] }>('/product-categories')
    setCategories(data.items)
    setSelected((current) => current && current !== 'new' ? data.items.find((item) => item.id === current.id) ?? current : current)
  }
  useEffect(() => { void load().catch(() => setError(t('loadError'))).finally(() => setLoading(false)) }, [t])
  const shown = categories.filter((item) => item.visible).length
  const published = categories.reduce((total, item) => total + item.publishedCount, 0)
  return <div className="page list-page otp-page product-categories-page">
    <div className="list-controls pc-band">
      <div className="pc-stats">
        <span className="pc-stat"><LayoutGrid size={16} /><strong>{categories.length}</strong>{t('productCategories')}</span>
        <span className="pc-stat"><Eye size={16} /><strong>{shown}</strong>{t('homeShown')}</span>
        {categories.length > shown && <span className="pc-stat pc-stat-muted"><EyeOff size={16} /><strong>{categories.length - shown}</strong>{t('homeHidden')}</span>}
        <span className="pc-stat"><Package size={16} />{t('productCategoryPublished', { count: published })}</span>
      </div>
      {editable && <button className="primary-button pc-add" onClick={() => setSelected('new')}><Plus size={17} />{t('productCategoryAdd')}</button>}
    </div>
    <div className="pc-body">
      {error && <p className="home-inline-error" role="alert">{error}</p>}
      {loading ? <p>{t('loading')}</p> : <div className="pc-grid">{categories.map((item) => <button type="button" key={item.id} className={`pc-card ${item.visible ? '' : 'pc-card-hidden'}`} onClick={() => setSelected(item)}>
        <span className="pc-cover">
          {item.image ? <img src={mediaUrl(item.image)} alt="" loading="lazy" /> : <ImageIcon size={36} />}
          <span className={`pc-state ${item.visible ? 'home-visible' : 'home-hidden'}`}>{t(item.visible ? 'homeShown' : 'homeHidden')}</span>
          <span className="pc-edit" aria-hidden="true"><Pencil size={15} /></span>
        </span>
        <span className="pc-info">
          <strong>{item.name}</strong>
          <span className="pc-meta"><span>#{item.id}</span><span>{t('homePosition')} {item.place}</span></span>
          <span className="pc-count"><Package size={14} />{t('productCategoryPublished', { count: item.publishedCount })}</span>
        </span>
      </button>)}</div>}
    </div>
    {selected && <ProductCategoryModal key={selected === 'new' ? 'new' : selected.id} item={selected === 'new' ? undefined : selected} editable={editable} onClose={() => setSelected(null)} onSaved={load} />}
  </div>
}
