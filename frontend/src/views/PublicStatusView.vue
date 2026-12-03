<template>
  <div class="min-h-screen bg-gray-50 dark:bg-dark-950">
    <PlazaNavBar />
    <main class="mx-auto max-w-5xl px-4 py-6 sm:px-6 lg:px-8 lg:py-8">
      <section class="mb-6">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div class="min-w-0">
            <h1 class="text-2xl font-bold tracking-tight text-gray-900 dark:text-white">
              {{ t('channelStatus.title') }}
            </h1>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ statusMeta }}
            </p>
          </div>
          <div class="flex items-center gap-2">
            <span
              class="inline-flex items-center px-2.5 py-1 rounded-full text-xs font-semibold"
              :class="overallChipClass"
            >
              <span class="w-1.5 h-1.5 rounded-full mr-1.5" :class="overallDotClass"></span>
              {{ overallLabel }}
            </span>
            <button
              type="button"
              class="h-8 w-8 rounded-lg flex items-center justify-center text-gray-500 hover:text-gray-700 hover:bg-gray-100 dark:text-gray-400 dark:hover:text-gray-200 dark:hover:bg-dark-700 transition-colors disabled:opacity-50"
              :disabled="loading"
              :title="t('common.refresh')"
              @click="manualReload"
            >
              <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
            </button>
          </div>
        </div>
      </section>

      <MonitorCardGrid
        :items="items"
        window="7d"
        :countdown-seconds="countdown"
        :loading="loading"
        :detail-cache="{}"
        @card-click="() => undefined"
      />
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import PlazaNavBar from '@/components/modelPlaza/PlazaNavBar.vue'
import MonitorCardGrid from '@/components/user/monitor/MonitorCardGrid.vue'
import Icon from '@/components/icons/Icon.vue'
import { listPublicServices } from '@/api/status'
import type { UserMonitorView } from '@/api/channelMonitor'
import { DEFAULT_INTERVAL_SECONDS, STATUS_OPERATIONAL } from '@/constants/channelMonitor'
import { useAutoRefresh } from '@/composables/useAutoRefresh'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

type OverallStatus = 'operational' | 'degraded' | 'unavailable'

const { t } = useI18n()
const appStore = useAppStore()

const items = ref<UserMonitorView[]>([])
const loading = ref(false)
const lastUpdated = ref<Date | null>(null)
let abortController: AbortController | null = null

const autoRefresh = useAutoRefresh({
  storageKey: 'public-status-auto-refresh',
  intervals: [60] as const,
  defaultInterval: DEFAULT_INTERVAL_SECONDS,
  onRefresh: () => reload(true),
  shouldPause: () => document.hidden || loading.value,
})
const countdown = autoRefresh.countdown

const overallStatus = computed<OverallStatus>(() => {
  if (items.value.length === 0) return 'operational'
  let failed = 0
  let degraded = 0
  for (const it of items.value) {
    if (it.primary_status === 'failed' || it.primary_status === 'error') failed += 1
    else if (it.primary_status !== STATUS_OPERATIONAL) degraded += 1
  }
  if (failed === items.value.length) return 'unavailable'
  if (failed > 0 || degraded > 0) return 'degraded'
  return 'operational'
})

const overallLabel = computed(() => t(`channelStatus.overall.${overallStatus.value}`))

const overallChipClass = computed(() => {
  switch (overallStatus.value) {
    case 'operational':
      return 'bg-emerald-100 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
    case 'unavailable':
      return 'bg-red-100 text-red-700 dark:bg-red-500/15 dark:text-red-300'
    case 'degraded':
    default:
      return 'bg-red-100 text-red-700 dark:bg-red-500/15 dark:text-red-300'
  }
})

const overallDotClass = computed(() => {
  switch (overallStatus.value) {
    case 'operational':
      return 'bg-emerald-500 animate-pulse'
    case 'unavailable':
      return 'bg-red-600 animate-pulse'
    case 'degraded':
    default:
      return 'bg-red-500 animate-pulse'
  }
})

const statusMeta = computed(() => {
  const time = lastUpdated.value
    ? lastUpdated.value.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
    : '--:--'
  return t('channelStatus.publicMeta', { time, minutes: 60, interval: 1 })
})

async function reload(silent = false) {
  if (abortController) abortController.abort()
  const ctrl = new AbortController()
  abortController = ctrl
  if (!silent) loading.value = true
  try {
    const res = await listPublicServices({ signal: ctrl.signal })
    if (ctrl.signal.aborted || abortController !== ctrl) return
    items.value = res.items || []
    lastUpdated.value = new Date()
  } catch (err: unknown) {
    const e = err as { name?: string; code?: string }
    if (e?.name === 'AbortError' || e?.code === 'ERR_CANCELED') return
    appStore.showError(extractApiErrorMessage(err, t('channelStatus.loadError')))
  } finally {
    if (abortController === ctrl) {
      if (!silent) loading.value = false
      countdown.value = DEFAULT_INTERVAL_SECONDS
      abortController = null
    }
  }
}

async function manualReload() {
  await reload(false)
}

onMounted(() => {
  void appStore.fetchPublicSettings()
  void reload(false)
  autoRefresh.setEnabled(true)
})

onBeforeUnmount(() => {
  abortController?.abort()
  autoRefresh.stop()
})
</script>
