<script setup lang="ts">
import cards from '../assets/lobby-cards.svg'
</script>

<template>
  <footer class="container">
    <details>
      <summary>Как играть?</summary>
      <p>
        Открой стол, выбери исход и укажи ставку в фишках. С подключённым кошельком подтверди ставку
        в MetaMask и дождись ответа крупье. Если закроешь стол раньше, открой его снова и нажми
        «Проверить ставку». Без кошелька игра идёт на локальные фишки.
      </p>
      <img :src="cards" width="520" height="230" alt="" />
    </details>
  </footer>
</template>
<style scoped>
footer {
  margin-top: 30px;
  padding: 18px 0 32px;
  border-top: 1px solid var(--color-divider);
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
