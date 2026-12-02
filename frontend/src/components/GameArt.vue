<script setup lang="ts">
import type { GameId } from '../demoGames'

defineProps<{ game: GameId }>()
</script>

<template>
  <span class="game-art" aria-hidden="true">
    <span v-if="game === 'coin'" class="coin-face"><span>✦</span></span>
    <span v-else-if="game === 'dice'" class="die-face">
      <span v-for="pip in 5" :key="pip" class="pip"></span>
    </span>
    <span v-else class="wheel-face"><span></span></span>
  </span>
</template>

<style scoped>
.game-art {
  position: relative;
  display: grid;
  place-items: center;
  aspect-ratio: 1;
  width: 100%;
  container-type: inline-size;
}

.coin-face {
  display: grid;
  place-items: center;
  width: 77%;
  aspect-ratio: 1;
  border: 0.045em solid #ffe6aa;
  border-radius: 50%;
  color: #784719;
  background: linear-gradient(145deg, #fff0b0 4%, #f9c775 35%, #b87239 83%, #f4bc67);
  box-shadow: inset 0 0 0 0.07em #8f512c, inset 0 0 0 0.11em #eeb374, 0.06em 0.09em #8f512c, 0.09em 0.15em 0.1em #130b2599;
  font-size: 77cqi;
  transform: rotate(-17deg);
}

.coin-face span {
  font-size: 0.55em;
  line-height: 1;
  text-shadow: 0 0.04em #ffe6aa;
}

.die-face {
  position: relative;
  width: 67%;
  aspect-ratio: 1;
  border: 0.025em solid #e8dbff;
  border-radius: 24%;
  background: linear-gradient(145deg, #f8edff, #d2afff 51%, #9469d9);
  box-shadow: inset -0.035em -0.04em #a072e3, 0.065em 0.095em #633f9d, 0.105em 0.16em 0.11em #130b259c;
  font-size: 72cqi;
  transform: rotate(17deg);
}

.pip {
  position: absolute;
  width: 14%;
  aspect-ratio: 1;
  border-radius: 50%;
  background: #482d73;
  box-shadow: 0 0.015em #f7e7ff;
  transform: translate(-50%, -50%);
}

.pip:nth-child(1) { top: 26%; left: 26%; }
.pip:nth-child(2) { top: 26%; left: 74%; }
.pip:nth-child(3) { top: 50%; left: 50%; }
.pip:nth-child(4) { top: 74%; left: 26%; }
.pip:nth-child(5) { top: 74%; left: 74%; }

.wheel-face {
  position: relative;
  display: grid;
  place-items: center;
  width: 78%;
  aspect-ratio: 1;
  border: 0.06em solid #9de8d4;
  border-radius: 50%;
  background: conic-gradient(#7fe1c8 0deg 22.5deg, #224858 22.5deg 45deg, #fb829f 45deg 67.5deg, #224858 67.5deg 90deg, #fb829f 90deg 112.5deg, #224858 112.5deg 135deg, #fb829f 135deg 157.5deg, #224858 157.5deg 180deg, #fb829f 180deg 202.5deg, #224858 202.5deg 225deg, #fb829f 225deg 247.5deg, #224858 247.5deg 270deg, #fb829f 270deg 292.5deg, #224858 292.5deg 315deg, #fb829f 315deg 337.5deg, #224858 337.5deg);
  box-shadow: inset 0 0 0 0.035em #173844, 0.05em 0.08em #437e80, 0.1em 0.15em 0.12em #130b2599;
  font-size: 77cqi;
  transform: rotate(16deg);
}

.wheel-face span {
  width: 46%;
  aspect-ratio: 1;
  border: 0.023em solid #9de8d4;
  border-radius: 50%;
  background: radial-gradient(circle at 43% 38%, #e8fff3 0 9%, #6eb8af 10% 27%, #244456 28%);
}
</style>
