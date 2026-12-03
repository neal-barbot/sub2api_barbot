<template>
  <div class="relative min-h-screen overflow-hidden bg-[#f4f7fb] text-[#1a1a2e] dark:bg-dark-950 dark:text-white">
    <div class="pointer-events-none absolute inset-0">
      <div class="absolute -left-24 top-[-6rem] h-[28rem] w-[28rem] rounded-full bg-sky-200/70 blur-3xl dark:bg-sky-900/30"></div>
      <div class="absolute right-[-8rem] top-24 h-[32rem] w-[36rem] rounded-full bg-indigo-100/80 blur-3xl dark:bg-indigo-950/40"></div>
      <div class="absolute bottom-[-10rem] left-1/4 h-[24rem] w-[40rem] rounded-full bg-blue-200/60 blur-3xl dark:bg-blue-950/30"></div>
    </div>

    <header class="relative z-20 px-4 py-5 sm:px-8">
      <nav class="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-4">
        <router-link to="/" class="flex min-w-0 items-center gap-2.5">
          <img :src="siteLogo || '/logo.svg'" alt="" class="h-9 w-9 shrink-0 rounded-full object-contain" />
          <span class="truncate text-lg font-semibold tracking-tight">{{ siteName }}</span>
        </router-link>
        <div class="hidden items-center gap-8 text-sm text-gray-600 md:flex dark:text-dark-300">
          <a href="#top" class="hover:text-gray-900 dark:hover:text-white">{{ t('home.marketing.navHome') }}</a>
          <a href="#routes" class="hover:text-gray-900 dark:hover:text-white">{{ t('home.marketing.navRoutes') }}</a>
          <router-link to="/status" class="hover:text-gray-900 dark:hover:text-white">{{ t('home.marketing.navStatus') }}</router-link>
          <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="hover:text-gray-900 dark:hover:text-white">{{ t('home.marketing.navDocs') }}</a>
        </div>
        <div class="flex items-center gap-2">
          <button
            type="button"
            class="flex h-10 w-10 items-center justify-center rounded-full text-gray-500 hover:bg-white/70 dark:text-dark-300 dark:hover:bg-dark-800"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="inline-flex h-10 items-center rounded-full border border-gray-900/80 px-4 text-sm font-medium text-gray-900 hover:bg-white dark:border-white/70 dark:text-white dark:hover:bg-white/10"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.marketing.start') }}
          </router-link>
        </div>
      </nav>
    </header>

    <main id="top" class="relative z-10 px-4 pb-20 pt-16 sm:px-8 sm:pt-24">
      <section class="mx-auto max-w-3xl text-center">
        <h1 class="flex flex-wrap items-center justify-center gap-3 text-4xl font-semibold tracking-tight sm:text-6xl">
          <span class="inline-flex items-center rounded-full border border-gray-900/80 px-4 py-1.5 text-lg font-medium sm:text-2xl dark:border-white/70">
            {{ t('home.marketing.badge') }}
          </span>
          <span class="bg-gradient-to-r from-[#1a1a2e] via-indigo-700 to-sky-500 bg-clip-text text-transparent dark:from-white dark:via-sky-200 dark:to-indigo-300">
            {{ t('home.marketing.title') }}
          </span>
        </h1>
        <p class="mx-auto mt-6 max-w-xl whitespace-pre-wrap text-base leading-7 text-gray-500 dark:text-dark-300">{{ siteSubtitle }}</p>
        <div class="mt-10 flex flex-wrap items-center justify-center gap-3">
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="inline-flex h-12 min-w-[8.5rem] items-center justify-center rounded-full bg-gray-950 px-6 text-sm font-medium text-white hover:bg-gray-800 dark:bg-white dark:text-gray-950 dark:hover:bg-gray-200"
          >
            {{ isAuthenticated ? t('home.goToDashboard') : t('home.marketing.tryNow') }}
          </router-link>
          <a
            href="#routes"
            class="inline-flex h-12 min-w-[8.5rem] items-center justify-center rounded-full border border-gray-300 bg-white/70 px-6 text-sm font-medium text-gray-800 hover:bg-white dark:border-dark-600 dark:bg-dark-900/60 dark:text-white dark:hover:bg-dark-800"
          >
            {{ t('home.marketing.viewRoutes') }}
          </a>
        </div>
      </section>

      <section class="mx-auto mt-24 max-w-6xl">
        <h2 class="text-center text-2xl font-semibold sm:text-3xl">{{ t('home.marketing.featuresTitle') }}</h2>
        <div class="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <article v-for="item in features" :key="item.title" class="rounded-3xl border border-white/80 bg-white/75 p-6 shadow-sm backdrop-blur dark:border-dark-700 dark:bg-dark-900/70">
            <h3 class="text-base font-semibold">{{ item.title }}</h3>
            <p class="mt-2 text-sm leading-6 text-gray-500 dark:text-dark-300">{{ item.desc }}</p>
          </article>
        </div>
      </section>

      <section id="routes" class="mx-auto mt-20 max-w-6xl scroll-mt-24">
        <h2 class="text-center text-2xl font-semibold sm:text-3xl">{{ t('home.marketing.routesTitle') }}</h2>
        <p class="mx-auto mt-3 max-w-2xl text-center text-sm text-gray-500 dark:text-dark-300">{{ t('home.marketing.routesNote') }}</p>
        <div class="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <article v-for="route in routes" :key="route.name" class="rounded-3xl border border-gray-200/80 bg-white p-6 dark:border-dark-700 dark:bg-dark-900">
            <h3 class="text-lg font-semibold">{{ route.name }}</h3>
            <p class="mt-2 text-sm leading-6 text-gray-500 dark:text-dark-300">{{ route.detail }}</p>
            <p class="mt-5 text-sm font-medium text-gray-900 dark:text-white">{{ t('home.marketing.rateLabel', { rate: route.rate }) }}</p>
          </article>
        </div>
      </section>
    </main>

    <footer class="relative z-10 border-t border-gray-200/70 px-4 py-8 text-center text-sm text-gray-500 dark:border-dark-800 dark:text-dark-400">
      <p>&copy; {{ currentYear }} {{ siteName }}</p>
      <div class="mt-3 flex items-center justify-center gap-4">
        <router-link to="/login" class="hover:text-gray-900 dark:hover:text-white">{{ t('home.login') }}</router-link>
        <router-link to="/status" class="hover:text-gray-900 dark:hover:text-white">{{ t('home.marketing.navStatus') }}</router-link>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

defineProps<{
  siteName: string
  siteLogo: string
  siteSubtitle: string
  docUrl: string
  isAuthenticated: boolean
  dashboardPath: string
}>()

const { t } = useI18n()
const isDark = ref(document.documentElement.classList.contains('dark'))
const currentYear = computed(() => new Date().getFullYear())

const features = computed(() => [
  { title: t('home.marketing.features.oneKey.title'), desc: t('home.marketing.features.oneKey.desc') },
  { title: t('home.marketing.features.billing.title'), desc: t('home.marketing.features.billing.desc') },
  { title: t('home.marketing.features.usage.title'), desc: t('home.marketing.features.usage.desc') },
  { title: t('home.marketing.features.failover.title'), desc: t('home.marketing.features.failover.desc') }
])

const routes = computed(() => [
  { name: t('home.marketing.routes.codex.name'), detail: t('home.marketing.routes.codex.detail'), rate: '1.5' },
  { name: t('home.marketing.routes.codexPro.name'), detail: t('home.marketing.routes.codexPro.detail'), rate: '1.5' },
  { name: t('home.marketing.routes.claude.name'), detail: t('home.marketing.routes.claude.detail'), rate: '2.5' },
  { name: t('home.marketing.routes.deepseek.name'), detail: t('home.marketing.routes.deepseek.detail'), rate: '1.0' }
])

function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}
</script>
