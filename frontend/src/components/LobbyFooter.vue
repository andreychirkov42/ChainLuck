<script setup lang="ts">
import cards from '../assets/lobby-cards.svg'
</script>

<template>
  <footer class="container">
    <div>
      <strong>Деморежим</strong>
      <p>Только виртуальные фишки · Сеть не подключена</p>
    </div>
    <details>
      <summary>Как играть?</summary>
      <p>
        Открой стол, прочитай правила и выбери исход и сумму в фишках. Запуск раундов пока
        недоступен. Баланс не меняется.
      </p>
      <img :src="cards" width="520" height="230" alt="" />
    </details>
  </footer>
</template>
<style scoped>
footer {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  gap: 12px;
  flex-wrap: wrap;
  margin-top: 30px;
  padding: 18px 0 32px;
  border-top: 1px solid var(--color-divider);
}
strong {
  font: 1.2rem var(--display-font);
}
strong::before {
  content: '✦';
  color: var(--color-gold);
  margin-right: 10px;
}
p {
  margin: 6px 0;
  font-size: 0.9375rem;
}
details {
  max-width: 26rem;
}
summary {
  cursor: pointer;
  color: var(--color-gold);
  padding-block: 12px;
}
img {
  display: block;
  width: min(100%, 260px);
  height: auto;
  margin: auto;
}
</style>
