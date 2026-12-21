<script setup lang="ts">
import { onMounted, ref, useTemplateRef } from 'vue'

const { game } = defineProps<{
  game: {
    name: string
    image: string
    suit: string
    rules: string
    options: readonly [string, string]
    action: string
  }
}>()
defineEmits<{ close: [] }>()

const table = useTemplateRef<HTMLDialogElement>('table')
const choice = ref(game.options[0])
const stake = ref(25)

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
          <img :src="game.image" width="600" height="414" alt="" />
        </div>
        <span class="caption"
          ><span aria-hidden="true">{{ game.suit }}</span> Деморежим</span
        >
      </div>
      <form method="dialog"><button aria-label="Закрыть стол">×</button></form>
      <div class="controls">
        <div class="balance">Баланс <strong>1 000 фишек</strong></div>
        <p>{{ game.rules }}</p>
        <fieldset>
          <legend>Твой выбор</legend>
          <div class="options">
            <label v-for="option in game.options" :key="option">
              <input v-model="choice" type="radio" name="choice" :value="option" />
              <span>{{ option }}</span>
            </label>
          </div>
        </fieldset>
        <fieldset>
          <legend>Ставка в фишках</legend>
          <div class="options">
            <label v-for="amount in [25, 50, 100, 250]" :key="amount">
              <input v-model="stake" type="radio" name="stake" :value="amount" />
              <span>{{ amount }}</span>
            </label>
          </div>
        </fieldset>
        <button class="launch" type="button" disabled>{{ game.action }} · {{ stake }}</button>
        <small>Запуск раундов пока недоступен</small>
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
img {
  display: block;
  width: 100%;
  height: auto;
  filter: drop-shadow(0 10px 6px #03241c99);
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
input {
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
  input {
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
.launch {
  width: 100%;
  padding: 14px;
  border: 0;
  border-radius: 5px;
  background: #79564b;
  color: var(--color-paper);
  font-weight: 600;
  cursor: not-allowed;
}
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
