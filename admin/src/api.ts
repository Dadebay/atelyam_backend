export type AdminUser = { id: number; username: string; superuser: boolean }
export type AdminAccount = { id: number; username: string; name: string; email: string; superuser: boolean; active: boolean; joined: string; lastPanelLogin: string | null; activeSessions: number }
export type Overview = {
  users: number
  products: number
  pendingProducts: number
  approvedProducts: number
  businesses: number
  pendingBusinesses: number
}
export type VisitKind = 'business' | 'product' | 'category' | 'business_category'
export type VisitCount = { visits: number; users: number; visitors: number; guestVisitors: number }
export type VisitReport = {
  from: string; to: string; timeZone: string; kind: VisitKind; total: VisitCount
  byKind: Record<VisitKind, VisitCount>
  daily: (VisitCount & { day: string })[]
  items: (VisitCount & { id: number; name: string; image: string; lastVisit: string })[]
  firstEventAt: string | null; hasMore: boolean; nextOffset: number
}
export type Product = {
  id: number
  name: string
  description: string
  price: string
  image: string
  category: string
  owner: string
  pending: boolean
  rejected: boolean
  viewCount: number
  created: string
}
export type Business = {
  id: number
  name: string
  owner: string
  status: string
  image: string
  productCount: number
  created: string
  phone?: string
  description?: string
  address?: string
  instagram?: string
  tiktok?: string
  youtube?: string
  website?: string
  lat?: string
  long?: string
  popular?: boolean
}
export type BusinessProduct = { id: number; name: string; image: string; category: string; pending: boolean; rejected: boolean; viewCount: number }
export type Event = {
  id: number
  actor: string
  targetKind: string
  targetId: number
  action: string
  created: string
}
export type ListResponse<T> = { items: T[]; nextOffset: number; hasMore: boolean; pendingCount?: number; totalCount?: number; statusCounts?: Partial<Record<'pending' | 'active' | 'inactive' | 'approved' | 'rejected' | 'all', number>> }
export type AppUser = { id: number; phone: string; name: string; active: boolean; staff: boolean; superuser: boolean; businessCount: number; productCount: number; deviceCount: number; deviceModel: string; devicePlatform: string; lastSeen: string | null; totalSeconds: number; joined: string }
export type UserProduct = { id: number; name: string; image: string; category: string; viewCount: number; lastViewedAt: string | null; favoritedAt: string | null }
export type UserInsights = { devices: { platform: string; model: string; osVersion: string; registeredAt: string | null }[]; favorites: UserProduct[]; recentlyViewed: UserProduct[]; topViewed: UserProduct | null; favoriteCategory: string | null }
export type PushAudience = 'all' | 'business' | 'customer' | 'inactive'
export type PushAudienceCounts = Record<PushAudience, { accounts: number; reachableUsers: number; devices: number; unlinkedDevices: number }>
export type BroadcastStatus = { requestId: string; state: 'queued' | 'sending' | 'sent' | 'failed'; total: number; sent: number; failed: number; unknown: number; pending: number }
export type OtpRecord = { id: number; region: 'TM' | 'UZ'; phone: string; code: string; sent: boolean; used: boolean; created: string }
export type HomeBanner = { id: number; image: string; description: string; place: number; visible: boolean; targetType: 'none' | 'product' | 'business'; targetId: number; targetName: string }
export type HomeCategory = { id: number; name: string; nameEn: string; nameRu: string; nameCh: string; nameUz: string; nameTr: string; image: string; place: number; visible: boolean }
export type HomeBusiness = { id: number; name: string; owner: string; image: string; place: number }
export type HomeTarget = { id: number; name: string; owner: string; image: string; categoryId?: number; categoryName?: string; status?: 'approved' | 'pending' | 'rejected'; productCount?: number }
export type HomeCategoryProduct = { id: number; name: string; owner: string; image: string; status: 'approved' | 'pending' | 'rejected' }
export type HomeContent = { banners: HomeBanner[]; categories: HomeCategory[]; featuredBusinesses: HomeBusiness[] }
export type ProductCategory = { id: number; name: string; nameEn: string; nameRu: string; nameCh: string; nameUz: string; nameTr: string; image: string; place: number; visible: boolean; publishedCount: number; totalCount: number }
export type DiscoveryMode = 'random' | 'only' | 'boost'
export type DiscoverySettings = { mode: DiscoveryMode; businessId: number; businessName: string; productCount: number; expiresAt: string | null }

function csrfToken(): string {
  return document.cookie
    .split('; ')
    .find((row) => row.startsWith('atelyam_admin_csrf='))
    ?.split('=')[1] ?? ''
}

export async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`/api/admin${path}`, {
    ...init,
    credentials: 'same-origin',
    headers: {
      ...(init?.body && !(init.body instanceof FormData) ? { 'Content-Type': 'application/json' } : {}),
      ...(init?.method && init.method !== 'GET' && path !== '/login' ? { 'X-CSRF-Token': csrfToken() } : {}),
      ...init?.headers,
    },
  })
  const body = await response.json().catch(() => ({}))
  if (!response.ok) {
    throw new Error(body.error || `İstek başarısız (${response.status})`)
  }
  return body as T
}

export function mediaUrl(path: string): string {
  return path ? `/media/${path.replace(/^\/+/, '')}` : ''
}
