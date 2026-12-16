<script setup lang="ts">
// The pet on the desktop: a painted or pixel sprite that blinks on its own, hops when it speaks or
// is tapped, bursts hearts on a tap, plays the egg when it hatches, and shows her mood as a
// small badge while she's writing or just replied. Every motion is a CSS animation on the
// compositor — no requestAnimationFrame loop, so it costs nothing while nothing happens.
// Adapted from the Nemini web client's MePet.vue (the card and its i18n stay on the site).
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { usePet } from './usePet'
import { PET_SPRITES, type PetSpecies } from './petSprites'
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

function hop() {
  happy.value = true
  setTimeout(() => { happy.value = false }, 650)
}

defineExpose({ hop })
watch(spoke, hop)
onMounted(scheduleBlink)
onBeforeUnmount(() => { alive = false; if (blinkTimer) clearTimeout(blinkTimer); if (blinkBack) clearTimeout(blinkBack) })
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
        <PetArt :species="species" :blink="blink" :happy="happy" :egg-stage="hatching ? eggStage : undefined" />
        <span v-for="h in hearts" :key="h" class="np-heart" :style="{ '--dx': `${((h % 5) - 2) * 7}px`, '--d': `${(h % 3) * 90}ms` }" aria-hidden="true">♥</span>
      </button>
      <span v-if="thinking" class="np-badge np-dots" aria-hidden="true"><i /><i /><i /></span>
      <span v-else-if="moodIcon" class="np-badge" aria-hidden="true">{{ moodIcon }}</span>
      <!-- marks that belong to the sprite itself (the overlay's Peek eyes): they stay on the pet, never on the bubble above it -->
      <slot name="side" />
    </div>
  </div>
</template>
