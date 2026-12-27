<script setup lang="ts">
import { onMounted, useTemplateRef } from 'vue'
import { useAnimation } from '../useAnimation'

const { preview } = defineProps<{ preview?: 'heads' | 'tails' }>()
const canvas = useTemplateRef<HTMLCanvasElement>('coin')
const ink = '#103e34'
const gold = '#ffda86'
const link = new Path2D('M10-16V-25A10 10 0 0 0-10-25V-4A10 10 0 0 0 10-4')
const star = new Path2D('M17 -39 Q20 -13 42 -10 Q20 -7 17 19 Q14 -7 -8 -10 Q14 -13 17 -39')
const durationMs = 1150
const tossHeight = 103
const coinRadius = 116
let tails = false
const { animate, loop, stop } = useAnimation()

function draw(angle: number, height: number) {
  const ctx = canvas.value?.getContext('2d')
  if (!ctx) return

  const disc = (x: number, y: number, radius: number, fill: string | CanvasGradient) => {
    ctx.fillStyle = fill
    ctx.beginPath()
    ctx.arc(x, y, radius, 0, Math.PI * 2)
    ctx.fill()
  }

  ctx.clearRect(0, 0, 1200, 828)
  ctx.save()
  if (preview) {
    ctx.translate(64, 64)
    ctx.scale(0.54, 0.54)
  } else {
    ctx.translate(600, 414)
    ctx.scale(2, 2)
    ctx.fillStyle = 'rgba(0, 20, 15, ' + (0.45 - height * 0.3) + ')'
    ctx.beginPath()
    ctx.ellipse(0, 149, 109 - height * 40, 11, 0, 0, Math.PI * 2)
    ctx.fill()
  }
  const tilt = Math.cos(angle)
  const edge = 14 * Math.abs(Math.sin(angle))
  if (!preview) ctx.translate(0, 26 - height * tossHeight)
  ctx.rotate(0.13 * Math.sin(angle / 2) * height)
  const metal = ctx.createLinearGradient(-90, -100, 90, 100)
  metal.addColorStop(0, '#bd6f29')
  metal.addColorStop(0.3, '#fff1b1')
  metal.addColorStop(0.55, '#f4b852')
  metal.addColorStop(0.8, '#ffe4a1')
  metal.addColorStop(1, '#ac5f24')

  for (let i = 12; i > 0 && edge > 0.1; i--) {
    ctx.save()
    ctx.translate(0, edge * (i / 12 - 0.5))
    ctx.scale(1, Math.max(0.012, Math.abs(tilt)))
    disc(0, 0, coinRadius - 1, i % 3 ? '#99501c' : gold)
    ctx.restore()
  }

  ctx.translate(0, -edge / 2)
  ctx.scale(1, Math.max(0.01, Math.abs(tilt)))
  disc(0, 0, coinRadius, ink)
  disc(0, 0, coinRadius - 3, metal)
  disc(0, 0, coinRadius - 10, ink)
  disc(0, 0, coinRadius - 12, metal)
  disc(0, 0, coinRadius - 25, ink)
  ctx.save()
  for (let i = 0; i < 64; i++) {
    disc(0, 97, 2, ink)
    ctx.fillStyle = gold
    ctx.fillRect(-1, -86, 2, i % 2 ? 8 : 17)
    ctx.rotate(Math.PI / 32)
  }
  ctx.restore()

  if (tilt >= 0) {
    ctx.rotate(Math.PI / 4)
    ctx.scale(1.7, 1.7)
    ctx.strokeStyle = metal
    ctx.lineWidth = 6
    ctx.lineCap = 'round'
    for (let i = 0; i < 4; i++) {
      ctx.stroke(link)
      ctx.rotate(Math.PI / 2)
    }
  } else {
    disc(-5, 0, 49, metal)
    disc(13, -12, 42, ink)
    ctx.fillStyle = gold
    ctx.fill(star)
  }
  ctx.restore()
}

const turn = 2 * Math.PI
let flight: { angle: number; height: number } | undefined
function reset() {
  stop()
  flight = undefined
  draw(tails ? Math.PI : 0, 0)
}
function wait() {
  const start = tails ? Math.PI : 0
  loop((seconds) => {
    const height = 0.85 * Math.abs(Math.sin((seconds * Math.PI) / 0.85))
    const angle = (start + seconds * turn * 2.5) % turn
    flight = { angle, height }
    draw(angle, height)
  })
}
function flip(toTails: boolean) {
  if (flight) {
    const { angle, height } = flight
    flight = undefined
    tails = toTails
    const target = toTails ? Math.PI : 0
    const travel = turn + ((target - angle + turn) % turn)
    return animate(780, (t) =>
      draw(
        angle + travel * (1 - (1 - t) ** 1.4),
        height * (1 - t) + (1 - height) * 4 * t * (1 - t),
      ),
    )
  }
  const start = tails ? Math.PI : 0
  const rotation = (tails === toTails ? 6 : 7) * Math.PI
  tails = toTails
  return animate(durationMs, (t) => draw(start + rotation * t, 4 * t * (1 - t)))
}

onMounted(() => draw(preview === 'tails' ? Math.PI : 0, 0))
defineExpose({ flip, wait, reset })
</script>

<template>
  <canvas
    ref="coin"
    :width="preview ? 128 : 1200"
    :height="preview ? 128 : 828"
    aria-hidden="true"
  ></canvas>
</template>

<style scoped>
canvas {
  display: block;
  position: relative;
  width: 100%;
  height: auto;
}
</style>
