<script setup lang="ts">
import lobbyCards from '../assets/lobby-cards.svg'
import BrandLogo from './BrandLogo.vue'
import LobbyNav from './LobbyNav.vue'
</script>

<template>
  <header class="lobby-header">
    <div class="container">
      <div class="top-bar">
        <BrandLogo />
        <LobbyNav />
        <span class="balance">1 000 фишек</span>
      </div>
      <div class="intro">
        <div class="intro-text">
          <p class="mode">Деморежим</p>
          <h1>Игровой зал</h1>
          <p class="description">Выбери игру и посмотри правила.</p>
        </div>
        <img class="cards" :src="lobbyCards" alt="" width="520" height="230" />
      </div>
    </div>
  </header>
</template>

<style scoped>
.lobby-header {
  --logo-color: var(--color-gold);
  background: var(--color-pine);
  color: var(--color-paper);
  border-bottom: 4px double var(--color-gold);
  overflow-wrap: anywhere;
}

.top-bar,
.balance,
.mode {
  display: flex;
  align-items: center;
  gap: 0.625rem;
}

.top-bar {
  flex-wrap: wrap;
  justify-content: space-between;
  min-height: 84px;
  padding-block: 14px;
  border-bottom: 1px solid rgb(237 199 134 / 30%);
}

.balance {
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.balance::before {
  content: '';
  width: 1.25em;
  aspect-ratio: 1;
  border: 0.18em dashed var(--color-gold);
  border-radius: 50%;
  background: var(--color-gold) padding-box;
  box-shadow: inset 0 0 0 0.12em var(--color-pine);
  outline: 1px solid var(--color-gold);
}

.intro {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.cards {
  align-self: flex-end;
  width: 46%;
  height: auto;
  flex: none;
}

@media (max-width: 40rem) {
  .intro {
    flex-direction: column;
    align-items: stretch;
  }

  .cards {
    align-self: center;
    width: min(100%, 400px);
  }
}

.intro-text {
  padding-block: clamp(24px, 3vw, 38px) clamp(30px, 4vw, 44px);
}

.mode {
  margin: 0 0 8px;
  font-size: 0.75rem;
  font-weight: 600;
  letter-spacing: 0.16em;
  text-transform: uppercase;
  color: var(--color-gold);
}

.mode::before {
  content: '';
  width: 28px;
  height: 1px;
  background: currentColor;
}

.description {
  margin: 14px 0 0;
  font-size: 1.0625rem;
}
</style>
