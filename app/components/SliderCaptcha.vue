<script setup lang="ts">
import { getFetchErrorMessage } from '~/composables/useAuth'

const emit = defineEmits<{
  verified: [payload: { id: string, positionPercent: number }]
}>()

const { t } = useI18n()
const toast = useToast()
const colorMode = useColorMode()

const THUMB_SIZE = 40
const TRACK_INSET = 4

interface CaptchaChallenge {
  id: string
  background: string
  piece: string
  backgroundDark?: string
  pieceDark?: string
  width: number
  height: number
  pieceY: number
  pieceWidth: number
  pieceHeight: number
}

const rootRef = ref<HTMLElement | null>(null)
const trackRef = ref<HTMLElement | null>(null)
const stageRef = ref<HTMLElement | null>(null)
const challenge = ref<CaptchaChallenge | null>(null)
const sliderPercent = ref(0)
const verified = ref(false)
const loading = ref(false)
const dragging = ref(false)
const shake = ref(false)
const confirming = ref(false)
const open = ref(false)
const trackWidth = ref(0)

function updateTrackWidth() {
  trackWidth.value = trackRef.value?.clientWidth ?? 0
}

function percentToPx(percent: number) {
  const max = Math.max(trackWidth.value - THUMB_SIZE - TRACK_INSET * 2, 0)
  return TRACK_INSET + (percent / 100) * max
}

const thumbLeft = computed(() => percentToPx(sliderPercent.value))
const isActive = computed(() => dragging.value || sliderPercent.value > 0.5)
const fillWidth = computed(() => `${Math.max(thumbLeft.value + THUMB_SIZE - TRACK_INSET, 0)}px`)
const hintOpacity = computed(() => {
  if (verified.value) return 0
  if (!isActive.value) return 1
  return Math.max(0, 1 - sliderPercent.value / 36)
})
const pieceTravelPercent = computed(() => {
  if (!challenge.value?.width) return 0
  return Math.max(0, 100 - (challenge.value.pieceWidth / challenge.value.width) * 100)
})
const pieceLeftPercent = computed(() => (sliderPercent.value / 100) * pieceTravelPercent.value)
const pieceStyle = computed(() => {
  if (!challenge.value) return {}
  return {
    left: `${pieceLeftPercent.value}%`,
    top: `${(challenge.value.pieceY / challenge.value.height) * 100}%`,
    width: `${(challenge.value.pieceWidth / challenge.value.width) * 100}%`,
    height: `${(challenge.value.pieceHeight / challenge.value.height) * 100}%`
  }
})
const stageAspect = computed(() => {
  if (!challenge.value?.width || !challenge.value.height) return '2 / 1'
  return `${challenge.value.width} / ${challenge.value.height}`
})
const isDark = computed(() => colorMode.value === 'dark')
const backgroundSrc = computed(() => {
  if (!challenge.value) return ''
  return isDark.value && challenge.value.backgroundDark
    ? challenge.value.backgroundDark
    : challenge.value.background
})
const pieceSrc = computed(() => {
  if (!challenge.value) return ''
  return isDark.value && challenge.value.pieceDark
    ? challenge.value.pieceDark
    : challenge.value.piece
})
const triggerLabel = computed(() => verified.value ? t('auth.captchaSuccess') : t('auth.captchaTrigger'))

async function loadChallenge() {
  loading.value = true
  verified.value = false
  dragging.value = false
  sliderPercent.value = 0
  try {
    challenge.value = await $fetch<CaptchaChallenge>('/api/auth/captcha')
  } catch (error: unknown) {
    challenge.value = null
    toast.add({
      title: getFetchErrorMessage(error, t('auth.captchaLoadFailed')),
      color: 'error'
    })
  } finally {
    loading.value = false
    await nextTick()
    updateTrackWidth()
  }
}

async function openPanel() {
  if (verified.value || confirming.value) return
  open.value = true
  if (!challenge.value && !loading.value) {
    await loadChallenge()
  } else {
    await nextTick()
    updateTrackWidth()
  }
}

function closePanel() {
  if (dragging.value || confirming.value) return
  open.value = false
}

async function reset() {
  open.value = false
  await loadChallenge()
}

function setSliderFromClientX(clientX: number, origin: 'track' | 'stage') {
  if (verified.value || loading.value || confirming.value) return
  if (origin === 'track') {
    if (!trackRef.value) return
    const rect = trackRef.value.getBoundingClientRect()
    const max = Math.max(rect.width - THUMB_SIZE - TRACK_INSET * 2, 1)
    const x = Math.min(
      Math.max(clientX - rect.left - THUMB_SIZE / 2 - TRACK_INSET, 0),
      max
    )
    sliderPercent.value = (x / max) * 100
    return
  }
  if (!stageRef.value || !challenge.value) return
  const rect = stageRef.value.getBoundingClientRect()
  const pieceWidth = (challenge.value.pieceWidth / challenge.value.width) * rect.width
  const max = Math.max(rect.width - pieceWidth, 1)
  const x = Math.min(Math.max(clientX - rect.left - pieceWidth / 2, 0), max)
  sliderPercent.value = (x / max) * 100
}

async function tryConfirm() {
  if (verified.value || !challenge.value?.id || confirming.value) return

  confirming.value = true
  try {
    const position = Math.round(sliderPercent.value)
    await $fetch('/api/auth/captcha/confirm', {
      method: 'POST',
      body: {
        id: challenge.value.id,
        captchaPosition: position
      }
    })
    verified.value = true
    emit('verified', {
      id: challenge.value.id,
      positionPercent: position
    })
    window.setTimeout(() => {
      open.value = false
    }, 450)
  } catch (error: unknown) {
    if (getFetchErrorMessage(error, '') === 'Cross-origin request denied') {
      toast.add({ title: t('auth.crossOriginDenied'), color: 'error' })
    }
    shake.value = true
    sliderPercent.value = 0
    await new Promise(resolve => window.setTimeout(resolve, 450))
    shake.value = false
    await loadChallenge()
  } finally {
    confirming.value = false
  }
}

function beginDrag(event: PointerEvent, origin: 'track' | 'stage') {
  if (verified.value || loading.value || confirming.value || !challenge.value) return
  dragging.value = true
  updateTrackWidth()
  if (origin === 'stage') {
    setSliderFromClientX(event.clientX, origin)
  }
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
}

function onPointerMove(event: PointerEvent, origin: 'track' | 'stage') {
  if (!dragging.value) return
  setSliderFromClientX(event.clientX, origin)
}

function onPointerUp() {
  if (!dragging.value) return
  dragging.value = false
  if (!verified.value) {
    void tryConfirm()
  }
}

function onThumbKeydown(event: KeyboardEvent) {
  if (verified.value || loading.value || confirming.value) return
  const step = event.shiftKey ? 8 : 2
  if (event.key === 'ArrowRight' || event.key === 'ArrowUp') {
    event.preventDefault()
    sliderPercent.value = Math.min(100, sliderPercent.value + step)
  } else if (event.key === 'ArrowLeft' || event.key === 'ArrowDown') {
    event.preventDefault()
    sliderPercent.value = Math.max(0, sliderPercent.value - step)
  } else if (event.key === 'Home') {
    event.preventDefault()
    sliderPercent.value = 0
  } else if (event.key === 'End') {
    event.preventDefault()
    sliderPercent.value = 100
  } else if (event.key === 'Enter' || event.key === ' ') {
    event.preventDefault()
    void tryConfirm()
  }
}

function onDocumentPointerDown(event: PointerEvent) {
  if (!open.value || !rootRef.value) return
  if (rootRef.value.contains(event.target as Node)) return
  closePanel()
}

function onDocumentKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') closePanel()
}

onMounted(() => {
  document.addEventListener('pointerdown', onDocumentPointerDown)
  document.addEventListener('keydown', onDocumentKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onDocumentPointerDown)
  document.removeEventListener('keydown', onDocumentKeydown)
})

let resizeObserver: ResizeObserver | undefined

watch(trackRef, (el, _, onCleanup) => {
  resizeObserver?.disconnect()
  resizeObserver = undefined
  if (!el) return
  updateTrackWidth()
  if (typeof ResizeObserver === 'undefined') return
  resizeObserver = new ResizeObserver(updateTrackWidth)
  resizeObserver.observe(el)
  onCleanup(() => {
    resizeObserver?.disconnect()
    resizeObserver = undefined
  })
})

defineExpose({ reset })
</script>

<template>
  <div
    ref="rootRef"
    data-testid="slider-captcha"
    class="relative"
  >
    <div
      v-if="open"
      class="absolute inset-x-0 bottom-[calc(100%+0.5rem)] z-30 rounded-xl border border-default bg-elevated p-3 shadow-lg"
      :class="shake ? 'captcha-shake' : ''"
    >
      <div
        ref="stageRef"
        class="relative overflow-hidden rounded-lg border border-default bg-muted/20"
        :style="{ aspectRatio: stageAspect }"
      >
        <UButton
          type="button"
          color="neutral"
          variant="ghost"
          size="xs"
          icon="i-lucide-x"
          class="absolute top-1.5 left-1.5 z-10 bg-elevated/90 shadow-sm"
          :aria-label="t('common.cancel')"
          @click="closePanel"
        />
        <div
          v-if="!challenge && loading"
          class="absolute inset-0 flex items-center justify-center"
        >
          <UIcon
            name="i-lucide-loader-2"
            class="size-5 animate-spin text-muted"
          />
        </div>
        <div
          v-else-if="!challenge"
          class="absolute inset-0 flex flex-col items-center justify-center gap-2 px-3 text-center"
        >
          <p class="text-sm text-muted">
            {{ t('auth.captchaLoadFailed') }}
          </p>
          <UButton
            type="button"
            size="xs"
            color="neutral"
            variant="soft"
            :label="t('auth.captchaRefresh')"
            @click="loadChallenge"
          />
        </div>

        <template v-else>
          <img
            :src="backgroundSrc"
            alt=""
            aria-hidden="true"
            class="pointer-events-none absolute inset-0 size-full object-fill"
            draggable="false"
          >
          <img
            :src="pieceSrc"
            alt=""
            aria-hidden="true"
            class="absolute touch-none drop-shadow-sm"
            :class="verified ? 'cursor-default' : dragging ? 'cursor-grabbing' : 'cursor-grab'"
            :style="pieceStyle"
            draggable="false"
            @pointerdown="beginDrag($event, 'stage')"
            @pointermove="onPointerMove($event, 'stage')"
            @pointerup="onPointerUp"
            @pointercancel="onPointerUp"
          >
          <div
            v-if="loading"
            class="absolute inset-0 z-10 flex items-center justify-center bg-elevated/55"
          >
            <UIcon
              name="i-lucide-loader-2"
              class="size-5 animate-spin text-muted"
            />
          </div>
          <UButton
            type="button"
            color="neutral"
            variant="ghost"
            size="xs"
            icon="i-lucide-refresh-cw"
            class="absolute top-1.5 right-1.5 z-20 bg-elevated/90 shadow-sm"
            :aria-label="t('auth.captchaRefresh')"
            :title="t('auth.captchaRefresh')"
            :disabled="loading || confirming || verified"
            @click="loadChallenge"
          />
          <div
            v-if="verified"
            class="pointer-events-none absolute inset-0 flex items-center justify-center bg-primary/20"
          >
            <span class="inline-flex items-center gap-1.5 rounded-full bg-elevated/90 px-3 py-1 text-sm font-medium text-primary shadow-sm">
              <UIcon
                name="i-lucide-check"
                class="size-4"
              />
              {{ t('auth.captchaSuccess') }}
            </span>
          </div>
        </template>
      </div>

      <div
        ref="trackRef"
        class="captcha-track relative mt-2 h-12 select-none overflow-hidden rounded-lg border transition-[background-color,border-color] duration-300"
        :class="[
          verified
            ? 'border-primary/35 bg-primary/10'
            : 'border-default bg-muted/20',
          loading ? 'opacity-70' : ''
        ]"
      >
        <div
          v-if="isActive && !verified"
          class="pointer-events-none absolute inset-y-1 left-1 rounded-md bg-primary/20 transition-[width] duration-75"
          :style="{ width: fillWidth }"
        />

        <p
          v-if="!verified"
          class="pointer-events-none absolute inset-0 flex items-center justify-center px-12 text-sm text-muted transition-opacity duration-150"
          :style="{ opacity: hintOpacity }"
        >
          {{ t('auth.captchaHint') }}
        </p>

        <div
          class="absolute top-1/2 -translate-y-1/2 touch-none rounded-md border transition-[left,background-color,border-color,color,box-shadow,transform] duration-150"
          :class="[
            verified
              ? 'z-20 border-primary bg-primary text-white shadow-sm shadow-primary/25'
              : isActive
                ? 'z-10 border-primary/45 bg-elevated text-primary shadow-md'
                : 'z-10 border-default/90 bg-elevated text-muted shadow-sm',
            dragging ? 'scale-[1.02] cursor-grabbing' : verified ? 'cursor-default' : 'cursor-grab'
          ]"
          :style="{
            left: `${thumbLeft}px`,
            width: `${THUMB_SIZE}px`,
            height: `${THUMB_SIZE}px`
          }"
          role="slider"
          tabindex="0"
          :aria-valuemin="0"
          :aria-valuemax="100"
          :aria-valuenow="Math.round(sliderPercent)"
          :aria-label="t('auth.captchaHint')"
          :aria-disabled="verified || loading || confirming"
          @pointerdown="beginDrag($event, 'track')"
          @pointermove="onPointerMove($event, 'track')"
          @pointerup="onPointerUp"
          @pointercancel="onPointerUp"
          @keydown="onThumbKeydown"
        >
          <div class="flex size-full items-center justify-center">
            <UIcon
              v-if="confirming || loading"
              name="i-lucide-loader-2"
              class="size-4 animate-spin"
              :class="verified ? 'text-white' : isActive ? 'text-primary' : 'text-muted'"
            />
            <UIcon
              v-else
              :name="verified ? 'i-lucide-check' : 'i-lucide-chevrons-right'"
              class="size-4"
            />
          </div>
        </div>
      </div>
    </div>

    <button
      type="button"
      class="flex h-12 w-full items-center justify-center gap-1.5 rounded-lg border text-sm transition-colors"
      :class="verified
        ? 'border-primary/35 bg-primary/10 font-medium text-primary'
        : 'border-default bg-muted/20 text-muted hover:border-primary/40 hover:text-default'"
      :disabled="verified"
      @click="openPanel"
    >
      <UIcon
        :name="verified ? 'i-lucide-check' : 'i-lucide-chevrons-right'"
        class="size-4"
      />
      {{ triggerLabel }}
    </button>
  </div>
</template>

<style scoped>
.captcha-shake {
  animation: captcha-shake 0.4s ease;
}

@keyframes captcha-shake {
  0%,
  100% {
    transform: translateX(0);
  }

  25%,
  75% {
    transform: translateX(-4px);
  }

  50% {
    transform: translateX(4px);
  }
}
</style>
