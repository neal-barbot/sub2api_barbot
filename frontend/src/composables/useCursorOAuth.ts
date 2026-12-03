import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import type { CursorTokenInfo } from '@/api/admin/cursor'

export function useCursorOAuth() {
  const appStore = useAppStore()
  const { t } = useI18n()

  const authUrl = ref('')
  const sessionId = ref('')
  const oauthState = ref('')
  const loading = ref(false)
  const error = ref('')

  const resetState = () => {
    authUrl.value = ''
    sessionId.value = ''
    oauthState.value = ''
    loading.value = false
    error.value = ''
  }

  const generateAuthUrl = async (
    proxyId?: number | null,
    redirectUri?: string
  ): Promise<boolean> => {
    loading.value = true
    authUrl.value = ''
    sessionId.value = ''
    oauthState.value = ''
    error.value = ''

    try {
      const payload: Record<string, unknown> = {}
      if (proxyId) payload.proxy_id = proxyId
      if (redirectUri) payload.redirect_uri = redirectUri

      const response = await adminAPI.cursor.generateAuthUrl(payload)
      authUrl.value = response.auth_url
      sessionId.value = response.session_id
      try {
        const parsed = new URL(response.auth_url)
        oauthState.value = parsed.searchParams.get('state') || ''
      } catch {
        oauthState.value = ''
      }
      return true
    } catch (err: any) {
      error.value =
        err.response?.data?.detail || t('admin.accounts.oauth.cursor.failedToGenerateUrl')
      appStore.showError(error.value)
      return false
    } finally {
      loading.value = false
    }
  }

  const exchangeAuthCode = async (params: {
    code?: string
    sessionId: string
    state?: string
    redirectUri?: string
    proxyId?: number | null
    name?: string
    concurrency?: number
    priority?: number
    groupIds?: number[]
    createAccount?: boolean
  }) => {
    if (!params.sessionId) {
      error.value = t('admin.accounts.oauth.cursor.missingExchangeParams')
      return null
    }

    loading.value = true
    error.value = ''

    try {
      const payload: Record<string, unknown> = {
        session_id: params.sessionId
      }
      if (params.code?.trim()) payload.code = params.code.trim()
      if (params.state?.trim()) payload.state = params.state.trim()
      if (params.redirectUri) payload.redirect_uri = params.redirectUri
      if (params.proxyId) payload.proxy_id = params.proxyId

      if (params.createAccount === false) {
        return await adminAPI.cursor.exchangeCodeTokens(payload as any)
      }

      if (params.name) payload.name = params.name
      if (params.concurrency != null) payload.concurrency = params.concurrency
      if (params.priority != null) payload.priority = params.priority
      if (params.groupIds?.length) payload.group_ids = params.groupIds

      return await adminAPI.cursor.exchangeCode(payload as any)
    } catch (err: any) {
      error.value =
        err.response?.data?.detail || t('admin.accounts.oauth.cursor.failedToExchangeCode')
      appStore.showError(error.value)
      return null
    } finally {
      loading.value = false
    }
  }

  const importTokens = async (params: {
    accessToken: string
    refreshToken: string
    proxyId?: number | null
    name: string
    concurrency?: number
    priority?: number
    groupIds?: number[]
  }) => {
    if (!params.accessToken.trim() || !params.refreshToken.trim() || !params.name.trim()) {
      error.value = t('admin.accounts.oauth.cursor.missingImportTokens')
      return null
    }

    loading.value = true
    error.value = ''

    try {
      const payload: Record<string, unknown> = {
        access_token: params.accessToken.trim(),
        refresh_token: params.refreshToken.trim(),
        name: params.name.trim()
      }
      if (params.proxyId) payload.proxy_id = params.proxyId
      if (params.concurrency != null) payload.concurrency = params.concurrency
      if (params.priority != null) payload.priority = params.priority
      if (params.groupIds?.length) payload.group_ids = params.groupIds

      return await adminAPI.cursor.importTokens(payload as any)
    } catch (err: any) {
      error.value =
        err.response?.data?.detail || t('admin.accounts.oauth.cursor.failedToImportTokens')
      appStore.showError(error.value)
      return null
    } finally {
      loading.value = false
    }
  }

  const buildCredentials = (tokenInfo: CursorTokenInfo): Record<string, unknown> => {
    const creds: Record<string, unknown> = {
      access_token: tokenInfo.access_token,
      expires_at: tokenInfo.expires_at
    }
    if (tokenInfo.refresh_token) creds.refresh_token = tokenInfo.refresh_token
    if (tokenInfo.id_token) creds.id_token = tokenInfo.id_token
    if (tokenInfo.email) creds.email = tokenInfo.email
    if (tokenInfo.plan_type) creds.plan_type = tokenInfo.plan_type
    return creds
  }

  const buildExtraInfo = (tokenInfo: CursorTokenInfo): Record<string, string> | undefined => {
    const extra: Record<string, string> = {}
    if (tokenInfo.email) extra.email = tokenInfo.email
    if (tokenInfo.plan_type) extra.plan_type = tokenInfo.plan_type
    return Object.keys(extra).length > 0 ? extra : undefined
  }

  return {
    authUrl,
    sessionId,
    oauthState,
    loading,
    error,
    resetState,
    generateAuthUrl,
    exchangeAuthCode,
    importTokens,
    buildCredentials,
    buildExtraInfo
  }
}
