<script setup lang="ts">
import { nextTick, ref, useTemplateRef } from 'vue'
import coin from '../assets/coin.png'
import dice from '../assets/dice.png'
import roulette from '../assets/roulette.png'

const games = [
  {
    id: 'roulette',
    suit: '♦',
    name: 'Рулетка',
    image: roulette,
    choice: 'Красное или чёрное',
    rules:
      'Выбери цвет сектора, на котором остановится шарик. Если выпадет ноль, оба цвета проигрывают.',
  },
  {
    id: 'coin',
    suit: '♠',
    name: 'Монетка',
    image: coin,
    choice: 'Орёл или решка',
    rules: 'Выбери сторону монеты. Если после броска она окажется сверху, ты выиграешь.',
  },
  {
    id: 'dice',
    suit: '♣',
    name: 'Кости',
    image: dice,
    choice: '1–3 или 4–6',
    rules:
      'Выбери диапазон от 1 до 3 или от 4 до 6. Для победы число на кубике должно попасть в выбранный диапазон.',
  },
]
const selected = ref<(typeof games)[number]>()
const rulesDialog = useTemplateRef<HTMLDialogElement>('rules')

async function showRules(game: (typeof games)[number]) {
  selected.value = game
  await nextTick()
  const dialog = rulesDialog.value
  if (!dialog) return
  dialog.showModal()
  dialog.scrollTop = 0
}
</script>
<template>
  <section id="games" tabindex="-1" class="container" aria-label="Игры">
    <button
      v-for="(game, index) in games"
      :key="game.id"
      type="button"
      class="table"
      :class="game.id"
      aria-haspopup="dialog"
      @click="showRules(game)"
    >
      <span class="number"
        ><span aria-hidden="true">{{ game.suit }}</span> Стол № 0{{ index + 1 }}</span
      >
      <span class="name">{{ game.name }}</span>
      <span>{{ game.choice }}</span>
      <span class="scene" aria-hidden="true">
        <svg viewBox="-125 -125 250 250" fill="none" stroke="currentColor" stroke-width=".34">
          <ellipse v-for="n in 60" :key="n" rx="39" ry="107" :transform="`rotate(${n * 3})`" />
          <circle r="91" />
          <circle r="94" />
          <circle r="113" />
          <circle r="116" stroke-dasharray="1 2" />
          <circle r="122" />
        </svg>
        <img :src="game.image" alt="" width="600" height="414" />
      </span>
      <span class="action">Правила <span aria-hidden="true">→</span></span>
    </button>
    <dialog v-if="selected" ref="rules" aria-labelledby="rules-title">
      <h2 id="rules-title" tabindex="-1" autofocus>{{ selected.name }}</h2>
      <p>{{ selected.rules }}</p>
      <form method="dialog"><button>Вернуться в зал</button></form>
    </dialog>
  </section>
</template>
<style scoped>
section {
  display: grid;
  grid-template-columns: 1.15fr 1fr;
  grid-auto-rows: minmax(clamp(216px, 19vw, 268px), auto);
  gap: 20px;
}
.table {
  --edge: #ae7e36;
  --tone: #b79652;
  --accent: var(--color-ink);
  --btn: var(--color-paper);
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  position: relative;
  border-radius: 14px;
  overflow: hidden;
  padding: clamp(26px, 2.4vw, 36px);
  background: radial-gradient(ellipse at 65% 35%, #fff5d5, transparent 75%), #f4dfb6;
  color: var(--color-ink);
  box-shadow: 0 6px 0 #092c25;
  isolation: isolate;
  text-align: left;
  border: 0;
  cursor: pointer;
  min-width: 0;
}
.table:focus-visible {
  outline-color: var(--color-gold);
}
.roulette {
  grid-row: span 2;
  padding: clamp(32px, 3vw, 48px);
}
.coin {
  --edge: #36735c;
  --tone: #548c74;
  background: linear-gradient(112deg, #c7e1ca, #a7d2bd);
}
.dice {
  --edge: #e4a462;
  --tone: #ffc98a;
  --accent: var(--color-paper);
  --btn: #65261b;
  background: linear-gradient(120deg, #a74131, #8a2c25);
  color: var(--color-paper);
}
.table::before {
  content: '';
  position: absolute;
  inset: 9px;
  border: 1px solid var(--edge);
  border-radius: 8px;
  pointer-events: none;
}
.number {
  font: italic 1rem var(--display-font);
}
.number span {
  font: 1.3rem Georgia;
  margin-right: 6px;
}
.roulette .number span {
  color: var(--color-accent);
}
.name {
  font: clamp(2rem, 3.8vw, 3.25rem)/1.05 var(--display-font);
  letter-spacing: -0.055em;
  margin: 8px 0;
}
.roulette .name {
  font-size: clamp(3rem, 6.8vw, 6rem);
}
.action {
  margin-top: auto;
  display: inline-flex;
  align-items: center;
  gap: 16px;
  color: var(--btn);
  background: var(--accent);
  border-radius: 5px;
  font-weight: 600;
  padding: 10px 16px;
}
.action span {
  font-size: 1.25em;
}
.scene {
  position: absolute;
  width: 58%;
  right: -4%;
  top: 50%;
  transform: translateY(-50%);
  z-index: -1;
}
.roulette .scene {
  width: 85%;
  right: -6%;
  top: auto;
  bottom: -1%;
  transform: none;
}
.scene img {
  display: block;
  width: 100%;
  height: auto;
  position: relative;
  filter: drop-shadow(3px 8px 3px #20150f46);
}
.scene svg {
  width: 111%;
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);
  color: var(--tone);
  opacity: 0.5;
}
@media (prefers-reduced-motion: no-preference) {
  img {
    transition: transform 0.35s;
  }
  .table:hover img {
    transform: translateY(-5px) rotate(-3deg);
  }
}
@container lobby (54rem <= width < 76rem) {
  .roulette .scene {
    bottom: 2%;
    width: 71%;
    right: -4%;
  }
}
@container lobby (width < 54rem) {
  section {
    grid-template-columns: 1fr;
    grid-auto-rows: auto;
    gap: 16px;
  }
  .table {
    grid-row: auto;
    padding: 20px;
    min-height: 12rem;
    font-size: 0.94rem;
  }
  .roulette {
    min-height: 14rem;
  }
  .name {
    font-size: 2rem;
  }
  .roulette .name {
    font-size: 2.5rem;
  }
  .table .scene {
    width: min(55%, 290px);
    right: -4%;
    bottom: auto;
    top: 55%;
    transform: translateY(-50%);
  }
  .action {
    padding: 9px 13px;
    gap: 8px;
  }
}
@container lobby (width < 23rem) {
  .table {
    padding: 16px;
    font-size: 0.875rem;
  }
  .table .name {
    font-size: 1.75rem;
  }
  .table .scene {
    top: 64%;
    width: 52%;
  }
}
@container lobby (width < 19rem) {
  .table .scene {
    position: relative;
    inset: auto;
    transform: none;
    width: 85%;
    align-self: center;
  }
  .action {
    flex-wrap: wrap;
    max-width: 100%;
  }
}
</style>
