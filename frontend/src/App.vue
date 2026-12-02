<script setup lang="ts">
import { computed, ref } from 'vue'
import GameArt from './components/GameArt.vue'
import { games, initialBalance, maxStake, playDemoRound } from './demoGames'
import type { DemoRound, GameId } from './demoGames'

const formatNumber = new Intl.NumberFormat('ru-RU')
const formatChange = new Intl.NumberFormat('ru-RU', { signDisplay: 'always' })
const gameId = ref<GameId>('coin')
const choice = ref<string>(games.coin.choices[0].id)
const stake = ref<number | ''>(25)
const balance = ref(initialBalance)
const roundCount = ref(0)
const history = ref<Array<DemoRound & { id: number }>>([])

const game = computed(() => games[gameId.value])
const stakeLimit = computed(() => Math.min(balance.value, maxStake))
const lastRound = computed(() => history.value.find((round) => round.gameId === gameId.value))
const canPlay = computed(
  () =>
    typeof stake.value === 'number' &&
    Number.isInteger(stake.value) &&
    stake.value >= 1 &&
    stake.value <= stakeLimit.value,
)

function selectGame(id: GameId) {
  if (id === gameId.value) return
  gameId.value = id
  choice.value = games[id].choices[0].id
}

function play() {
  if (!canPlay.value || typeof stake.value !== 'number') return

  const result = playDemoRound(gameId.value, choice.value, stake.value, balance.value)
  if (!result) return

  balance.value = result.balance
  roundCount.value += 1
  history.value = [{ ...result, id: roundCount.value }, ...history.value.slice(0, 7)]
}

function refill() {
  balance.value = initialBalance
  stake.value = 25
}
</script>

<template>
  <header class="site-header">
    <div class="frame header-inner">
      <a class="wordmark" href="#top">
        <span class="brand-mark" aria-hidden="true">✦</span>
        Chain<span>Luck</span>
      </a>

      <nav class="site-nav" aria-label="Основная навигация">
        <a href="#games">Игры</a>
        <a href="#history">История</a>
      </nav>

      <div class="balance" aria-label="Демобаланс" aria-live="polite">
        <span class="balance-mark" aria-hidden="true">◆</span>
        <strong>{{ formatNumber.format(balance) }}</strong>
        <span>фишек</span>
      </div>
    </div>
  </header>

  <main id="top" class="frame page">
    <section class="hero" aria-labelledby="hero-title">
      <div class="hero-copy">
        <div class="mode-label"><span></span> Локальное демо</div>
        <h1 id="hero-title">Игры <span>ChainLuck</span></h1>
        <p>Выбери игру и проведи пробный раунд с виртуальными фишками.</p>
        <a class="primary-button hero-button" href="#games">Выбрать игру</a>
      </div>

      <div class="hero-art" aria-hidden="true">
        <div class="hero-orbit hero-orbit--outer"></div>
        <div class="hero-orbit hero-orbit--inner"></div>
        <span class="art-spark art-spark--one">✧</span>
        <span class="art-spark art-spark--two">✦</span>
        <div class="hero-piece hero-piece--wheel"><GameArt game="roulette" /></div>
        <div class="hero-piece hero-piece--coin"><GameArt game="coin" /></div>
        <div class="hero-piece hero-piece--dice"><GameArt game="dice" /></div>
      </div>
    </section>

    <div id="games" class="game-layout">
      <section class="game-picker" aria-labelledby="games-title">
        <h2 id="games-title">Выбор игры</h2>
        <ul class="game-list">
          <li v-for="(item, id) in games" :key="id">
            <button
              class="game-tile"
              type="button"
              :class="[item.theme, { 'is-selected': gameId === id }]"
              :aria-pressed="gameId === id"
              @click="selectGame(id)"
            >
              <span class="tile-art"><GameArt :game="id" /></span>
              <span class="tile-text">
                <strong>{{ item.title }}</strong>
                <span>{{ item.subtitle }}</span>
              </span>
              <span class="tile-indicator" aria-hidden="true"></span>
            </button>
          </li>
        </ul>
      </section>

      <section class="round-panel" aria-labelledby="round-title">
        <div class="round-heading">
          <h2 id="round-title">{{ game.title }}</h2>
          <span class="payout-label">Выплата ×2</span>
        </div>

        <p class="game-detail">{{ game.detail }}</p>

        <form class="round-form" @submit.prevent="play">
          <fieldset>
            <legend>Твой прогноз</legend>
            <div class="choices">
              <label v-for="option in game.choices" :key="option.id" class="choice">
                <input v-model="choice" type="radio" name="prediction" :value="option.id" />
                <span>{{ option.label }}</span>
              </label>
            </div>
          </fieldset>

          <label class="stake-label" for="stake">Ставка</label>
          <div class="stake-field">
            <input
              id="stake"
              v-model.number="stake"
              type="number"
              inputmode="numeric"
              min="1"
              :max="stakeLimit"
              step="1"
              :disabled="balance === 0"
              required
            />
            <span>фишек</span>
          </div>

          <button v-if="balance > 0" class="primary-button" type="submit" :disabled="!canPlay">
            Сыграть демораунд
          </button>
          <button v-else class="primary-button" type="button" @click="refill">
            Пополнить демобаланс
          </button>
        </form>

        <div class="round-result" role="status">
          <template v-if="lastRound">
            <span><span class="sr-only">Раунд {{ lastRound.id }}. </span>{{ lastRound.outcome }}</span>
            <strong :class="lastRound.change > 0 ? 'is-win' : 'is-loss'">
              {{ formatChange.format(lastRound.change) }} фишек
            </strong>
          </template>
        </div>
      </section>
    </div>

    <section id="history" class="history-panel" aria-labelledby="history-title">
      <div class="history-header">
        <h2 id="history-title">История демораундов</h2>
        <span v-if="history.length > 0">Последние {{ history.length }} из {{ roundCount }}</span>
      </div>
      <p v-if="history.length === 0" class="history-empty">Здесь появится результат первого раунда.</p>
      <ul v-else class="round-list">
        <li v-for="round in history" :key="round.id">
          <span class="history-game"><span>#{{ round.id }}</span> {{ games[round.gameId].title }}</span>
          <span class="history-outcome">{{ round.outcome }}</span>
          <span class="history-stake">Ставка {{ formatNumber.format(round.stake) }}</span>
          <strong :class="round.change > 0 ? 'is-win' : 'is-loss'">
            {{ formatChange.format(round.change) }}
          </strong>
        </li>
      </ul>
    </section>
  </main>

  <footer class="frame site-footer">
    <span>ChainLuck</span>
    <span>Демо в браузере · без подключения к сети</span>
  </footer>
</template>
