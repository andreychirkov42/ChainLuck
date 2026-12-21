<script setup lang="ts">
import { useTemplateRef } from 'vue'

const historyDialog = useTemplateRef<HTMLDialogElement>('history')
const fairnessDialog = useTemplateRef<HTMLDialogElement>('fairness')

function openDialog(dialog: HTMLDialogElement | null) {
  if (!dialog) return
  dialog.showModal()
  dialog.scrollTop = 0
}
</script>

<template>
  <nav aria-label="Игровой зал">
    <a href="#games">Игры</a>
    <button type="button" aria-haspopup="dialog" @click="openDialog(historyDialog)">История</button>
    <button type="button" aria-haspopup="dialog" @click="openDialog(fairnessDialog)">
      Честность
    </button>
  </nav>

  <dialog ref="history" aria-labelledby="history-title">
    <h2 id="history-title" tabindex="-1" autofocus>История раундов</h2>
    <p>Раундов пока нет. В демоверсии можно изучить правила трёх игр. Ставки ещё недоступны.</p>
    <form method="dialog"><button>Вернуться в зал</button></form>
  </dialog>

  <dialog ref="fairness" aria-labelledby="fairness-title">
    <h2 id="fairness-title" tabindex="-1" autofocus>Как проверить раунд</h2>
    <p>Проверка результата запланирована и пока недоступна. Вот как она будет устроена.</p>
    <ol>
      <li>До ставки крупье публикует хеш секретного числа.</li>
      <li>После ставки крупье раскрывает число. Его хеш должен совпасть с опубликованным.</li>
      <li>Игрок сможет пересчитать результат раунда и сравнить его с результатом контракта.</li>
    </ol>
    <form method="dialog"><button>Вернуться в зал</button></form>
  </dialog>
</template>

<style scoped>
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
