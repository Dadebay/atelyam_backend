import { useEffect, useState, type FormEvent } from 'react'
import { Calendar, Check, Clock3, Eye, EyeOff, KeyRound, Mail, MonitorSmartphone, ShieldCheck, Trash2, Users } from 'lucide-react'
import { request, type AdminAccount, type AdminUser } from './api'
import { useI18n } from './i18n'
import './admin-accounts.css'

export function AdminAccountsPage({ currentUser, onSignedOut }: { currentUser: AdminUser; onSignedOut: () => void }) {
  const { t, formatDate, formatDateTime } = useI18n()
  const [accounts, setAccounts] = useState<AdminAccount[]>([])
  const [selectedId, setSelectedId] = useState(currentUser.id)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')
  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [success, setSuccess] = useState('')
  const [confirmRemove, setConfirmRemove] = useState(false)
  const [removeError, setRemoveError] = useState('')
  const [removed, setRemoved] = useState('')
  const [showPasswords, setShowPasswords] = useState(false)

  async function load() {
    const data = await request<{ items: AdminAccount[] }>('/admin-accounts')
    setAccounts(data.items)
  }

  useEffect(() => {
    let active = true
    request<{ items: AdminAccount[] }>('/admin-accounts')
      .then((data) => { if (active) setAccounts(data.items) })
      .catch(() => { if (active) setLoadError(t('loadError')) })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [t])

  const selected = accounts.find((item) => item.id === selectedId) ?? accounts[0]

  function choose(id: number) {
    setSelectedId(id)
    setCurrentPassword('')
    setNewPassword('')
    setConfirmPassword('')
    setError('')
    setSuccess('')
    setConfirmRemove(false)
    setRemoveError('')
    setRemoved('')
  }

  async function removeAccount(account: AdminAccount) {
    setBusy(true)
    setRemoveError('')
    try {
      await request(`/admin-accounts/${account.id}`, { method: 'DELETE' })
      choose(currentUser.id)
      setAccounts((items) => items.filter((item) => item.id !== account.id))
      setRemoved(t('adminRemoved', { name: account.username }))
    } catch (cause) {
      const message = cause instanceof Error ? cause.message : ''
      setRemoveError(t(message.includes('SMS device') ? 'adminRemoveDevice' : 'adminRemoveError'))
    } finally {
      setBusy(false)
    }
  }

  async function changePassword(event: FormEvent) {
    event.preventDefault()
    if (!selected) return
    if (newPassword.length < 12 || newPassword.length > 128) {
      setError(t('adminPasswordLength'))
      return
    }
    if (newPassword !== confirmPassword) {
      setError(t('adminPasswordMismatch'))
      return
    }
    setBusy(true)
    setError('')
    setSuccess('')
    try {
      const result = await request<{ ok: boolean; signedOut: boolean }>(`/admin-accounts/${selected.id}/password`, {
        method: 'POST',
        body: JSON.stringify({ currentPassword, newPassword, confirmPassword }),
      })
      setCurrentPassword('')
      setNewPassword('')
      setConfirmPassword('')
      if (result.signedOut) {
        onSignedOut()
        return
      }
      setSuccess(t('adminPasswordChanged'))
      await load()
    } catch (cause) {
      const message = cause instanceof Error ? cause.message : ''
      setError(message.includes('Current password is incorrect') ? t('adminPasswordCurrentWrong') : t('adminPasswordError'))
    } finally {
      setBusy(false)
    }
  }

  const activeCount = accounts.filter((item) => item.active).length
  const strength = Math.min(newPassword.length / 12, 1)
  const fieldType = showPasswords ? 'text' : 'password'
  const initial = (account: AdminAccount) => (account.name || account.username).slice(0, 1).toUpperCase()
  return <div className="page list-page otp-page admin-accounts-page">
    <div className="list-controls pc-band">
      <div className="pc-stats">
        <span className="pc-stat"><Users size={16} /><strong>{accounts.length}</strong>{t('adminAccounts')}</span>
        <span className="pc-stat"><Check size={16} /><strong>{activeCount}</strong>{t('active')}</span>
      </div>
    </div>
    <div className="aa-body">
    {loadError && <p className="admin-account-error" role="alert">{loadError}</p>}
    {removed && <p className="admin-account-success" role="status"><Check size={16} />{removed}</p>}
    {loading ? <p>{t('loading')}</p> : <div className="admin-accounts-layout">
      <section className="admin-accounts-list" aria-label={t('adminAccounts')}>
        {accounts.map((account) => <button type="button" key={account.id} className={`admin-account-row ${selected?.id === account.id ? 'selected' : ''}`} onClick={() => choose(account.id)} aria-pressed={selected?.id === account.id}>
          <span className="admin-account-avatar">{initial(account)}</span>
          <span className="admin-account-row-text"><strong>{account.name || account.username}{account.id === currentUser.id && <small className="aa-you">{t('adminAccountYou')}</small>}</strong><span>@{account.username}</span></span>
          <span className={`admin-account-state ${account.active ? '' : 'inactive'}`}>{t(account.active ? 'active' : 'inactive')}</span>
        </button>)}
      </section>
      {selected && <section className="admin-account-detail">
        <div className="admin-account-detail-head"><span className="admin-account-detail-icon">{initial(selected)}</span><div><h2>{selected.name || selected.username}</h2><p>@{selected.username} · #{selected.id}</p><div className="aa-badges"><span className="status status-active"><ShieldCheck size={13} />{t(selected.superuser ? 'admin' : 'staff')}</span><span className={`status ${selected.active ? 'status-active' : 'status-inactive'}`}><span className="status-dot" />{t(selected.active ? 'active' : 'inactive')}</span></div></div></div>
        <div className="admin-account-facts">
          <div><span><Mail size={14} />{t('adminAccountEmail')}</span><strong>{selected.email || '—'}</strong></div>
          <div><span><Calendar size={14} />{t('joined')}</span><strong>{formatDate(selected.joined)}</strong></div>
          <div><span><MonitorSmartphone size={14} />{t('adminActiveSessions')}</span><strong>{selected.activeSessions}</strong></div>
          <div className="aa-wide"><span><Clock3 size={14} />{t('adminLastPanelLogin')}</span><strong>{selected.lastPanelLogin ? formatDateTime(selected.lastPanelLogin) : t('adminNeverLoggedIn')}</strong></div>
        </div>
        <form className="admin-password-form" onSubmit={(event) => void changePassword(event)}>
          <div className="admin-password-heading"><KeyRound size={19} /><h3>{t('adminChangePassword')}</h3><button type="button" className="aa-eye" onClick={() => setShowPasswords((value) => !value)} aria-pressed={showPasswords} aria-label={showPasswords ? 'Hide' : 'Show'}>{showPasswords ? <EyeOff size={17} /> : <Eye size={17} />}</button></div>
          <p>{t('adminPasswordHint')}</p>
          <label>{t('adminCurrentPassword')}<input type={fieldType} autoComplete="current-password" value={currentPassword} onChange={(event) => setCurrentPassword(event.target.value)} required disabled={busy || !selected.active} /></label>
          <div className="admin-password-fields"><label>{t('adminNewPassword')}<input type={fieldType} autoComplete="new-password" minLength={12} maxLength={128} value={newPassword} onChange={(event) => setNewPassword(event.target.value)} required disabled={busy || !selected.active} /></label><label>{t('adminConfirmPassword')}<input type={fieldType} autoComplete="new-password" minLength={12} maxLength={128} value={confirmPassword} onChange={(event) => setConfirmPassword(event.target.value)} required disabled={busy || !selected.active} /></label></div>
          {newPassword.length > 0 && <div className="aa-strength" aria-hidden="true"><span style={{ width: `${strength * 100}%` }} className={strength >= 1 ? 'ok' : ''} /></div>}
          {selected.id === currentUser.id && <div className="admin-password-note"><Clock3 size={15} />{t('adminSelfSignOut')}</div>}
          {error && <p className="admin-account-error" role="alert">{error}</p>}
          {success && <p className="admin-account-success" role="status"><Check size={16} />{success}</p>}
          <button className="primary-button" type="submit" disabled={busy || !selected.active}>{t(busy ? 'saving' : 'adminSavePassword')}</button>
        </form>
        {currentUser.superuser && selected.id !== currentUser.id && <div className="admin-remove">
          <p>{t(confirmRemove ? 'adminRemoveConfirm' : 'adminRemoveHint', { name: selected.username })}</p>
          {removeError && <p className="admin-account-error" role="alert">{removeError}</p>}
          <div>
            {confirmRemove && <button type="button" className="quiet-button" onClick={() => setConfirmRemove(false)} disabled={busy}>{t('cancel')}</button>}
            <button type="button" className="danger-button" onClick={() => confirmRemove ? void removeAccount(selected) : setConfirmRemove(true)} disabled={busy}><Trash2 size={15} />{t(confirmRemove ? 'adminRemoveYes' : 'adminRemove')}</button>
          </div>
        </div>}
      </section>}
    </div>}
    </div>
  </div>
}
