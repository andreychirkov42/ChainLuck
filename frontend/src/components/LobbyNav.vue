<script setup lang="ts">
import { ref, useTemplateRef } from 'vue'
import BetHistory from './BetHistory.vue'

const showHistory = ref(false)
const fairnessDialog = useTemplateRef<HTMLDialogElement>('fairness')

function openDialog(dialog: HTMLDialogElement | null) {
  if (!dialog) return
  dialog.showModal()
  dialog.scrollTop = 0
}

function openHistory() {
  fairnessDialog.value?.close()
  showHistory.value = true
}
</script>

<template>
  <nav aria-label="Игровой зал">
    <a href="#games">Игры</a>
    <button type="button" aria-haspopup="dialog" @click="showHistory = true">История</button>
    <button type="button" aria-haspopup="dialog" @click="openDialog(fairnessDialog)">
      Честность
    </button>
  </nav>

  <BetHistory v-if="showHistory" @close="showHistory = false" />

  <dialog ref="fairness" aria-labelledby="fairness-title">
    <h2 id="fairness-title" tabindex="-1" autofocus>Как проверить раунд</h2>
    <p>Без кошелька исход выбирает браузер. В сети 31337 результат рассчитывает контракт.</p>
    <ol>
      <li>До ставки крупье публикует хеш секретного числа.</li>
      <li>После ставки крупье раскрывает число. Его хеш должен совпасть с опубликованным.</li>
      <li>
        Приложение вычисляет Keccak-256 от секрета и сида игрока, повторяет расчёт игры и сверяет
        исход и выплату с событием контракта.
      </li>
    </ol>
    <p>Открой завершённую ставку в истории, чтобы увидеть исходные данные и результат проверки.</p>
    <form method="dialog" class="actions">
      <button type="button" aria-haspopup="dialog" @click="openHistory">Открыть историю</button>
      <button>Вернуться в зал</button>
    </form>
  </dialog>
</template>

<style scoped>
.actions {
  display: flex;
  gap: 0.5rem;
  flex-wrap: wrap;
}
nav {
  display: flex;
  flex-wrap: wrap;
  column-gap: clamp(1rem, 3vw, 2.5rem);
  font-weight: 600;
}
nav a,
nav button {
  display: grid;
  place-items: center;
  min-height: 44px;
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
  text-decoration: none;
  cursor: pointer;
}
nav a,
nav button:hover,
nav button:focus-visible {
  color: var(--color-gold);
}
nav a {
  position: relative;
}
nav a::after {
  content: '';
  position: absolute;
  bottom: 0;
  width: 100%;
  height: 7px;
  background: currentColor;
  clip-path: polygon(
    0 43%,
    40% 43%,
    50% 0,
    60% 43%,
    100% 43%,
    100% 57%,
    60% 57%,
    50% 100%,
    40% 57%,
    0 57%
  );
}
@media (max-width: 52rem) {
  nav {
    order: 1;
    width: 100%;
    margin: 0;
    justify-content: space-between;
  }
}
</style>
