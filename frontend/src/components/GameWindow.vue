<script setup lang="ts">
import { computed, watch, nextTick, onMounted, ref, useTemplateRef } from 'vue'
import {
  balance as localBalance,
  balanceText as localText,
  formatChips,
  minimumStake,
  payoutRate,
  payoutChips,
  play,
  restart,
  stakeError,
  stakes,
  type Game,
} from '../demo'
import {
  connected,
  connection,
  contractChips,
  refreshingChips,
  useContractGame,
} from '../useContractGame'
import DiceRoll from './DiceRoll.vue'
import CoinFlip from './CoinFlip.vue'
import RouletteWheel from './RouletteWheel.vue'

const { game } = defineProps<{ game: Game }>()
defineEmits<{ close: [] }>()

const table = useTemplateRef<HTMLDialogElement>('table')
const coin = useTemplateRef('coin')
const firstDie = useTemplateRef('firstDie')
const secondDie = useTemplateRef('secondDie')
const wheel = useTemplateRef('wheel')
const progress = {
  coin: 'Монетка в воздухе…',
  dice: 'Кости в движении…',
  roulette: 'Колесо вращается…',
}
const animating = ref(false)
const { busy, waiting, notice, playContract, ticket } = useContractGame(game)
const locked = computed(() => animating.value || busy.value || waiting.value)
const balance = computed(() =>
  connected.value ? Number(contractChips.value ?? 0n) : localBalance.value,
)
const balanceText = computed(() =>
  connected.value ? (contractChips.value?.toLocaleString('ru-RU') ?? '…') : localText.value,
)
const status = useTemplateRef<HTMLElement>('status')
const choice = ref(game.options[0])
const belowMinimum = computed(() => balance.value < minimumStake)
const amountText = ref(belowMinimum.value ? '' : String(Math.min(balance.value, 25)))
watch(
  ticket,
  (saved) => {
    if (!saved) return
    amountText.value = String(saved.stake)
    choice.value = saved.choice
  },
  { immediate: true },
)
const stake = computed(() => (/^\d+$/.test(amountText.value) ? Number(amountText.value) : NaN))
const rate = computed(() => payoutRate(game, choice.value))
const error = computed(() =>
  !belowMinimum.value && !locked.value ? stakeError(stake.value, rate.value, balance.value) : '',
)
const message = ref('')
const launchBlocked = computed(
  () =>
    busy.value ||
    animating.value ||
    (!waiting.value && (refreshingChips.value || belowMinimum.value || !!error.value)),
)

function selectAmount(amount: number) {
  amountText.value = String(amount)
  message.value = ''
}

function waitForResult() {
  coin.value?.wait()
  firstDie.value?.wait()
  secondDie.value?.wait(1.17)
  wheel.value?.wait()
}

async function playRound() {
  if (launchBlocked.value) return
  message.value = ''
  const round = connected.value
    ? await playContract(choice.value, stake.value, waitForResult)
    : play(game, choice.value, stake.value)
  if (!round) {
    coin.value?.reset()
    firstDie.value?.reset()
    secondDie.value?.reset()
    wheel.value?.reset()
    return
  }
  const animation =
    coin.value?.flip(round.result === game.options[1]) ??
    (round.dice && firstDie.value && secondDie.value
      ? Promise.all([firstDie.value.roll(round.dice[0]), secondDie.value.roll(round.dice[1])]).then(
          ([first, second]) => first && second,
        )
      : undefined) ??
    (round.sector !== undefined ? wheel.value?.spin(round.sector) : undefined)
  if (animation) {
    animating.value = true
    message.value = progress[game.id]
    const completed = await animation
    animating.value = false
    if (!completed) return
  }
  const sign = round.change > 0 ? '+' : ''
  message.value = `Раунд №${round.id} · ${round.result} · ${sign}${formatChips(round.change)}`
  if (belowMinimum.value) {
    await nextTick()
    status.value?.focus()
  }
}

async function startOver() {
  if (!window.confirm('Очистить историю всех игр и начать заново с 1 000 фишек?')) return
  restart()
  amountText.value = '25'
  choice.value = game.options[0]
  message.value = 'Новая игра · 1 000 фишек'
  await nextTick()
  table.value?.querySelector<HTMLInputElement>('input[name="choice"]:checked')?.focus()
}

onMounted(() => table.value?.showModal())
</script>

<template>
  <dialog ref="table" aria-labelledby="game-title" @close="$emit('close')">
    <div class="layout">
      <div class="felt">
        <h2 id="game-title" tabindex="-1" autofocus>{{ game.name }}</h2>
        <div class="scene">
          <svg aria-hidden="true" viewBox="-125 -125 250 250" fill="none" stroke="currentColor">
            <circle r="117" stroke-width=".5" />
            <circle r="112" stroke-dasharray="1 3" />
            <circle r="104" stroke-width=".4" />
          </svg>
          <CoinFlip v-if="game.id === 'coin'" ref="coin" />
          <div v-else-if="game.id === 'dice'" class="dice">
            <DiceRoll ref="firstDie" />
            <DiceRoll ref="secondDie" />
          </div>
          <RouletteWheel v-else ref="wheel" />
        </div>
        <span class="caption"
          ><span aria-hidden="true">{{ game.suit }}</span> {{ game.options.join(' / ') }}</span
        >
      </div>
      <form method="dialog"><button aria-label="Закрыть стол">×</button></form>
      <div class="controls">
        <div class="balance">
          {{ connected ? 'Фишки в контракте' : 'Локальный баланс' }}
          <strong>{{ animating ? '…' : balanceText }}</strong>
        </div>
        <p>{{ game.rules }}</p>
        <fieldset :disabled="locked || belowMinimum" @change="message = ''">
          <legend>Твой выбор</legend>
          <div class="options">
            <label v-for="option in game.options" :key="option">
              <input v-model="choice" type="radio" name="choice" :value="option" />
              <span :class="{ side: game.id === 'coin' }">
                <CoinFlip
                  v-if="game.id === 'coin'"
                  class="mini"
                  :preview="option === game.options[0] ? 'heads' : 'tails'"
                />
                {{ option }}
                <b>×{{ (payoutRate(game, option) / 100).toLocaleString('ru-RU') }}</b>
              </span>
            </label>
          </div>
        </fieldset>
        <fieldset :disabled="locked || belowMinimum">
          <legend id="stake-label">Ставка в фишках (от {{ minimumStake }})</legend>
          <input
            v-model="amountText"
            class="amount"
            type="text"
            inputmode="numeric"
            aria-labelledby="stake-label"
            aria-describedby="stake-hint"
            :aria-invalid="!!error"
            @input="message = ''"
          />
          <div class="options">
            <button
              type="button"
              class="preset"
              v-for="amount in stakes"
              :key="amount"
              :aria-pressed="stake === amount"
              :disabled="amount > balance"
              @click="selectAmount(amount)"
            >
              {{ amount }}
            </button>
          </div>
          <small id="stake-hint" aria-live="polite" :class="{ error: !!error }">{{
            waiting || busy
              ? ''
              : error ||
                (!belowMinimum && !locked
                  ? 'Выплата при выигрыше — ' +
                    formatChips(Number(payoutChips(BigInt(stake), rate)))
                  : '')
          }}</small>
        </fieldset>
        <button
          class="launch"
          type="button"
          :disabled="!locked && belowMinimum"
          :aria-disabled="launchBlocked"
          @click="playRound"
        >
          {{
            busy
              ? 'Ожидание…'
              : waiting
                ? 'Проверить ставку'
                : animating
                  ? game.id === 'roulette'
                    ? 'Вращение…'
                    : 'Бросок…'
                  : error || belowMinimum
                    ? game.action
                    : game.action + ' · ' + stake
          }}
        </button>
        <small ref="status" role="status" tabindex="-1"
          >{{ message || notice }}
          <span v-if="connected && !connection">Выбери сеть 31337.</span>
          <span v-else-if="connected && (contractChips === undefined || refreshingChips) && !locked"
            >Ожидаем баланс.</span
          >
          <span v-else-if="belowMinimum && !locked"
            >Минимальная ставка — {{ minimumStake }} фишек.</span
          >
        </small>
        <button
          v-if="!connected && belowMinimum && !animating"
          class="restart"
          type="button"
          @click="startOver"
        >
          Начать заново
        </button>
      </div>
    </div>
  </dialog>
</template>

<style scoped>
dialog {
  width: min(94%, 990px);
  max-height: 94dvh;
  border: 1px solid var(--color-gold);
  border-radius: 10px;
  padding: 0;
}
dialog::backdrop {
  background: #021711cc;
  backdrop-filter: blur(5px);
}
.layout {
  display: grid;
  grid-template-columns: 56% 44%;
  position: relative;
}
.felt {
  background: radial-gradient(ellipse, #17654e, #052f29 80%);
  color: var(--color-paper);
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: space-between;
  padding: 24px 0;
}
h2 {
  align-self: flex-start;
  margin: 0 24px;
  font: 2.25rem/1.1 var(--display-font);
}
.dice {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  aspect-ratio: 600 / 414;
  overflow: hidden;
}
.dice canvas {
  flex: 0 0 80%;
  min-width: 0;
  margin-inline: -20%;
}
.dice canvas:first-child {
  transform: translateY(-9%);
}
.dice canvas:last-child {
  transform: translateY(9%);
}
label:has(b) {
  flex-basis: 5.2em;
}
label:has(b) span {
  padding-block: 8px;
}
label b {
  font-size: 0.85em;
}
.scene {
  position: relative;
  width: 92%;
  margin: 1rem 0;
}
svg {
  position: absolute;
  height: 110%;
  top: -5%;
  left: 50%;
  transform: translateX(-50%);
  color: var(--color-gold);
  opacity: 0.6;
}
.caption {
  color: var(--color-gold);
  font: italic 1.25rem var(--display-font);
}
form {
  position: absolute;
  top: 10px;
  right: 10px;
}
form button {
  background: transparent;
  color: inherit;
  padding: 0;
  width: 44px;
  height: 44px;
  font-size: 2rem;
  line-height: 1;
}
.controls {
  padding: 54px 32px 28px;
}
.balance {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: baseline;
  padding-bottom: 10px;
  border-bottom: 1px solid #96733d70;
}
strong {
  font: bold 1.25rem var(--display-font);
}
p {
  margin: 12px 0;
}
fieldset {
  border: 0;
  min-width: 0;
  padding: 0;
  margin: 20px 0;
}
legend {
  padding: 0 0 8px;
  font-weight: 600;
}
.options {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
label {
  position: relative;
  flex: 1 0 3.5em;
}
label span {
  display: grid;
  place-items: center;
  min-height: 44px;
  height: 100%;
  border: 1px solid #897052;
  border-radius: 5px;
  font-weight: 600;
}
.side {
  grid-template-columns: auto auto;
  justify-content: center;
  column-gap: 6px;
  padding: 5px;
}
.side .mini {
  grid-row: span 2;
  width: 28px;
  pointer-events: none;
}
.amount,
.preset {
  border: 1px solid #897052;
  border-radius: 5px;
  min-height: 44px;
}
.amount {
  width: 100%;
  padding: 6px 12px;
  background: #fffdf6;
  margin-bottom: 8px;
}
.amount[aria-invalid='true'] {
  border-color: var(--color-accent);
}
.error {
  color: var(--color-accent);
}
#stake-hint {
  min-height: 1.45em;
}
.preset {
  flex: 1 0 2.8em;
  background: transparent;
  cursor: pointer;
}
.preset[aria-pressed='true'] {
  background: var(--color-ink);
  color: var(--color-paper);
  font-weight: bold;
  text-decoration: underline;
}
.preset:focus-visible {
  outline-color: var(--color-accent);
}
.preset:disabled {
  border-style: dashed;
  cursor: not-allowed;
  color: #675f53;
  background: transparent;
}
label input {
  position: absolute;
  inset: 0;
  margin: 0;
  width: 100%;
  height: 100%;
  opacity: 0;
  cursor: pointer;
}
input:hover + span {
  background: #efdfbf;
}
input:checked + span {
  background: var(--color-ink);
  color: var(--color-paper);
  border-color: var(--color-ink);
  box-shadow:
    inset 0 0 0 3px var(--color-ink),
    inset 0 0 0 4px var(--color-gold);
}
input:focus-visible + span {
  outline: 3px solid var(--color-accent);
  outline-offset: 2px;
}
@media (forced-colors: active) {
  label {
    display: grid;
    justify-items: center;
    align-content: center;
    gap: 4px;
    min-height: 44px;
    cursor: pointer;
  }
  label input {
    position: static;
    width: 1em;
    height: 1em;
    opacity: 1;
  }
  label span {
    min-height: 0;
    border: none;
  }
}
input:disabled {
  cursor: not-allowed;
}
input:disabled + span {
  background: transparent;
  color: #675f53;
  border-style: dashed;
  box-shadow: none;
}
.launch {
  width: 100%;
  padding: 14px;
  border: 0;
  border-radius: 5px;
  background: var(--color-accent);
  color: var(--color-paper);
  font-weight: 600;
  cursor: pointer;
}
.launch[aria-disabled='true'] {
  background: #79564b;
  cursor: not-allowed;
}
.restart {
  display: block;
  margin: 8px auto 0;
  min-height: 44px;
  background: transparent;
  border: none;
  text-decoration: underline;
  cursor: pointer;
}
.launch:focus-visible {
  outline-color: var(--color-ink);
}
small span,
small {
  display: block;
  margin-top: 8px;
  text-align: center;
}
@media (max-width: 48rem) {
  .layout {
    display: block;
  }
  .felt {
    padding: 16px 0;
  }
  h2 {
    margin: 0 64px 0 16px;
    font-size: 1.75rem;
  }
  .scene {
    width: min(86%, 36dvh, 360px);
    margin: 8px 0;
  }
  .caption {
    font-size: 1rem;
  }
  form button,
  form button:focus-visible {
    color: var(--color-paper);
    outline-color: var(--color-gold);
  }
  .controls {
    padding: 16px;
  }
  fieldset {
    margin: 14px 0;
  }
}
</style>
