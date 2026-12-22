<script setup lang="ts">
import cards from '../assets/lobby-cards.svg'
</script>

<template>
  <footer class="container">
    <details>
      <summary>Как играть?</summary>
      <p>
        Выбери стол, исход и ставку. Угадаешь — получишь ставку обратно и столько же сверху.
        Ошибёшься — потеряешь ставку. Баланс общий для всех игр. Перезагрузка страницы сбрасывает
        баланс и историю.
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
