<script setup lang="ts">
// The pet on the desktop: a painted or pixel sprite that blinks on its own, hops when it speaks or
// is tapped, bursts hearts on a tap, plays the egg when it hatches, and shows her mood as a
// small badge while she's writing or just replied. Every motion is a CSS animation on the
// compositor — no requestAnimationFrame loop, so it costs nothing while nothing happens.
// Adapted from the Nemini web client's MePet.vue (the card and its i18n stay on the site).
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { usePet } from './usePet'
import { PET_SPRITES, type PetSpecies } from './petSprites'
import { acts, reactionPicker, type PetAct, type Trigger } from './petReactions'
import PetArt from './PetArt.vue'

const props = defineProps<{
  /** px per sprite pixel (integer scaling keeps the pixels crisp) */
  scale?: number
  /** she's writing right now */
  thinking?: boolean
  /** the face of her last reply (`mood` frame), shown briefly as a badge */
  mood?: string
  /** something sits above the pet (its card): no bubble meanwhile */
  quiet?: boolean
  /** The shell is guiding the pointer or the human is moving the pet. */
  busy?: boolean
}>()
const emit = defineEmits<{ (e: 'tap', ev: MouseEvent): void, (e: 'grab', ev: PointerEvent): void, (e: 'menu', ev: MouseEvent): void }>()

const { pet, skin, egg, bubble, spoke, hatching, hearts, hush } = usePet()
const blink = ref(false)
const happy = ref(false)
let blinkTimer: ReturnType<typeof setTimeout> | null = null
let blinkBack: ReturnType<typeof setTimeout> | null = null
let alive = true

// The painted sheets have extra transparent space around each pose.
const size = computed(() => (skin.value === 'pixel' ? 16 : 20) * (props.scale || 4))
const species = computed<PetSpecies | null>(() => {
  const s = pet.value?.species as PetSpecies | undefined
  return s && Object.hasOwn(PET_SPRITES, s) ? s : null
})
const eggStage = ref('whole')
watch(hatching, (active, _, cleanup) => {
  if (!active) return
  eggStage.value = 'whole'
  const stages = [
    setTimeout(() => { eggStage.value = 'crack1' }, 650),
    setTimeout(() => { eggStage.value = 'crack2' }, 1250),
    setTimeout(() => { eggStage.value = 'open' }, 1800),
  ]
  cleanup(() => stages.forEach(clearTimeout))
}, { immediate: true })
const rarity = computed(() => pet.value?.rarity || 'common')
const visible = computed(() => !!pet.value && !pet.value.muted && !egg.value)
const moodIcon = computed(() => ({
  happy: '♪', sad: '…', angry: '!', surprised: '!?', blushing: '♡', smug: '~', thinking: '…', asleep: 'z',
  // the desktop app's Peek (what the human is up to): hard at work, playing
  focused: '✎', gaming: '★',
} as Record<string, string>)[props.mood || ''] || '')

function scheduleBlink() {
  if (!alive) return
  blinkTimer = setTimeout(() => {
    if (!alive) return
    blink.value = true
    blinkBack = setTimeout(() => { blink.value = false; scheduleBlink() }, 140)
  }, 3000 + Math.random() * 3000)
}

const reduced = matchMedia('(prefers-reduced-motion: reduce)')
const paused = ref(document.hidden || reduced.matches)
function syncPause() { paused.value = document.hidden || reduced.matches }
const act = ref<PetAct>()
const pick = reactionPicker()
let endAct: ReturnType<typeof setTimeout> | undefined
let idleTimer: ReturnType<typeof setTimeout> | undefined
let endHop: ReturnType<typeof setTimeout> | undefined
const canAct = computed(() => skin.value === '2d' && visible.value && !!species.value &&
  !paused.value && !props.quiet && !hatching.value)

function stopAct() {
  clearTimeout(endAct)
  act.value = undefined
}

function scheduleIdle() {
  clearTimeout(idleTimer)
  if (!canAct.value) return
  idleTimer = setTimeout(() => {
    if (!bubble.value && !props.thinking && !props.mood) react('idle')
    scheduleIdle()
  }, 180_000 + Math.random() * 180_000)
}

function react(trigger: Trigger) {
  if (!canAct.value || (trigger !== 'tap' && (props.busy || happy.value))) return
  if (act.value && trigger !== 'tap') return
  const next = pick(trigger, performance.now(), pet.value)
  if (!next) return
  clearTimeout(endAct)
  act.value = next
  endAct = setTimeout(stopAct, acts[next].ms)
  if (trigger !== 'idle') scheduleIdle()
}

// Keep the familiar single hop for pixel pets and for NemSky's guide.
function hop() {
  stopAct()
  clearTimeout(endHop)
  happy.value = true
  endHop = setTimeout(() => { happy.value = false }, 650)
}

function tapped() {
  if (skin.value === 'pixel' || reduced.matches) hop()
  else react('tap')
}

defineExpose({ hop, tapped })
watch(spoke, () => skin.value === 'pixel' ? hop() : react('speech'))
watch([canAct, species, () => pet.value?.companion_uuid], () => {
  stopAct()
  scheduleIdle()
}, { immediate: true })
onMounted(() => {
  scheduleBlink()
  document.addEventListener('visibilitychange', syncPause)
  reduced.addEventListener('change', syncPause)
})
onBeforeUnmount(() => {
  alive = false
  if (blinkTimer) clearTimeout(blinkTimer)
  if (blinkBack) clearTimeout(blinkBack)
  clearTimeout(endHop)
  clearTimeout(idleTimer)
  stopAct()
  document.removeEventListener('visibilitychange', syncPause)
  reduced.removeEventListener('change', syncPause)
})
</script>

<template>
  <div v-if="visible" class="np" :class="[`r-${rarity}`, { happy, hatching, thinking }]">
    <Transition v-if="!quiet" name="np-bubble">
      <div v-if="bubble" class="np-bubble" data-hit role="status" aria-live="polite" @click="hush">{{ bubble }}</div>
    </Transition>
    <div class="np-wrap">
      <button
        type="button" class="np-btn" data-hit="alpha" :style="{ width: `${size}px`, height: `${size}px` }"
        :aria-label="pet?.name || pet?.species"
        @pointerdown="emit('grab', $event)" @click="emit('tap', $event)" @contextmenu.prevent="emit('menu', $event)"
      >
        <PetArt :species="species" :pet="pet" :blink="blink" :happy="happy" :act="act" :egg-stage="hatching ? eggStage : undefined" />
        <span v-for="h in hearts" :key="h" class="np-heart" :style="{ '--dx': `${((h % 5) - 2) * 7}px`, '--d': `${(h % 3) * 90}ms` }" aria-hidden="true">♥</span>
      </button>
      <span v-if="thinking" class="np-badge np-dots" aria-hidden="true"><i /><i /><i /></span>
      <span v-else-if="moodIcon" class="np-badge" aria-hidden="true">{{ moodIcon }}</span>
      <!-- marks that belong to the sprite itself (the overlay's Peek eyes): they stay on the pet, never on the bubble above it -->
      <slot name="side" />
    </div>
  </div>
</template>
