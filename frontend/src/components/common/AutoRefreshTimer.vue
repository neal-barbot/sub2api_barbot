<template>
  <slot :countdown="countdown" />
</template>

<script setup lang="ts">
import { ref, watch, onMounted, onUnmounted } from 'vue'
import { useIntervalFn } from '@vueuse/core'

const props = withDefaults(
  defineProps<{
    enabled: boolean
    intervalSeconds: number
    blocked?: boolean
    silentUntil?: number
  }>(),
  {
    blocked: false,
    silentUntil: 0
  }
)

const emit = defineEmits<{
  refresh: []
}>()

const countdown = ref(0)

const syncCountdown = (seconds = props.intervalSeconds) => {
  countdown.value = Math.max(0, seconds)
}

const resetCountdown = () => {
  syncCountdown(props.intervalSeconds)
}

const inSilentWindow = () => {
  return props.silentUntil > 0 && Date.now() < props.silentUntil
}

const { pause, resume } = useIntervalFn(
  () => {
    if (!props.enabled) return
    if (document.hidden) return
    if (props.blocked) return

    if (inSilentWindow()) {
      countdown.value = Math.max(0, Math.ceil((props.silentUntil - Date.now()) / 1000))
      return
    }

    if (countdown.value <= 0) {
      syncCountdown()
      emit('refresh')
      return
    }

    countdown.value -= 1
  },
  1000,
  { immediate: false }
)

watch(
  () => props.enabled,
  (enabled) => {
    if (enabled) {
      syncCountdown()
      if (!props.blocked) {
        resume()
      }
      return
    }
    pause()
    countdown.value = 0
  },
  { immediate: true }
)

watch(
  () => props.intervalSeconds,
  (seconds) => {
    if (props.enabled) {
      syncCountdown(seconds)
    }
  }
)

watch(
  () => props.blocked,
  (blocked) => {
    if (!props.enabled) return
    if (blocked) {
      pause()
      return
    }
    resume()
  }
)

onMounted(() => {
  if (props.enabled && !props.blocked) {
    syncCountdown()
    resume()
  }
})

onUnmounted(() => {
  pause()
})

defineExpose({
  resetCountdown,
  syncCountdown
})
</script>
