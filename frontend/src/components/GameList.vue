<script setup lang="ts">
import coin from '../assets/coin.png'
import dice from '../assets/dice.png'
import roulette from '../assets/roulette.png'

const games = [
  {
    id: 'coin',
    name: 'Монетка',
    image: coin,
    choice: 'Орёл или решка',
    rules: 'Выбери сторону монеты. Если после броска она окажется сверху, ты выиграешь.',
  },
  {
    id: 'dice',
    name: 'Кости',
    image: dice,
    choice: '1–3 или 4–6',
    rules:
      'Выбери диапазон от 1 до 3 или от 4 до 6. Для победы число на кубике должно попасть в выбранный диапазон.',
  },
  {
    id: 'roulette',
    name: 'Рулетка',
    image: roulette,
    choice: 'Красное или чёрное',
    rules:
      'Выбери цвет сектора, на котором остановится шарик. Если выпадет ноль, оба цвета проигрывают.',
  },
]
</script>

<template>
  <section id="games" tabindex="-1" class="container" aria-label="Игры">
    <details v-for="game in games" :key="game.id" class="game">
      <summary>
        <img :src="game.image" alt="" width="600" height="414" />
        <span class="name">{{ game.name }}</span>
        <span class="choice">{{ game.choice }}</span>
        <span class="action">Правила</span>
      </summary>
      <p>{{ game.rules }}</p>
    </details>
  </section>
</template>

<style scoped>
.game {
  border-bottom: 1px solid var(--color-divider);
  overflow-wrap: anywhere;
}

summary {
  display: grid;
  grid-template-columns: min(18%, 180px) 29% 1fr auto;
  align-items: center;
  gap: 4%;
  padding: 10px 1.5% 10px 0;
  cursor: pointer;
  list-style: none;
}

summary::-webkit-details-marker {
  display: none;
}

summary:hover,
summary:focus-visible,
.game[open] {
  background: #e8dfc471;
}

img {
  width: 100%;
  height: auto;
}

.name {
  font:
    clamp(2.125rem, 3.8vw, 3.25rem) / 1.1 Georgia,
    serif;
  letter-spacing: -0.045em;
}

.choice {
  color: #49584d;
  font-size: 1.0625rem;
}

.action {
  display: flex;
  align-items: center;
  gap: 1rem;
  color: var(--color-accent);
  font-weight: 600;
}

.action::after {
  content: '';
  width: 0.55em;
  height: 0.55em;
  border: solid currentColor;
  border-width: 0 2px 2px 0;
  transform: rotate(45deg);
}

.game[open] .action::after {
  transform: rotate(225deg);
}

p {
  max-width: 62ch;
  margin: 0 min(4%, 24px) 24px calc(min(18%, 180px) + 4%);
}

@media (max-width: 50rem) {
  summary {
    grid-template-columns: 29% 1fr;
    gap: 4px 4%;
    padding-block: 18px;
  }

  img {
    grid-row: 1 / 4;
  }

  .name {
    font-size: 1.8rem;
  }

  .choice,
  .action {
    font-size: 0.9375rem;
  }

  .action {
    gap: 0.625rem;
  }

  p {
    margin-inline: 4%;
  }
}
</style>
