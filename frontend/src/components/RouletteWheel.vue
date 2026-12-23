<script setup lang="ts">
import { onMounted, useTemplateRef } from 'vue'
import { redNumbers } from '../demo'
import { useAnimation } from '../useAnimation'

const canvas = useTemplateRef<HTMLCanvasElement>('wheel')
const animate = useAnimation()
const order = [
  0, 32, 15, 19, 4, 21, 2, 25, 17, 34, 6, 27, 13, 36, 11, 30, 8, 23, 10, 5, 24, 16, 33, 1, 20, 14,
  31, 9, 22, 18, 29, 7, 28, 12, 35, 3, 26,
]
const turn = 2 * Math.PI
const sector = turn / order.length
const gold = '#ffdb91'
const ink = '#132e29'
const pocket = 143
const track = 199
let position = 0

function draw(angle: number, ballAngle: number, radius: number) {
  const ctx = canvas.value?.getContext('2d')
  if (!ctx) return
  ctx.setTransform(2, 0, 0, 2, 600, 400)
  ctx.clearRect(-300, -200, 600, 414)
  ctx.scale(1, 0.82)

  const disc = (r: number, fill: string | CanvasGradient, stroke = ink) => {
    ctx.beginPath()
    ctx.arc(0, 0, r, 0, turn)
    ctx.fillStyle = fill
    ctx.fill()
    ctx.strokeStyle = stroke
    ctx.stroke()
  }
  const brass = ctx.createLinearGradient(-165, -145, 165, 145)
  brass.addColorStop(0, '#9e5727')
  brass.addColorStop(0.25, '#fff1b7')
  brass.addColorStop(0.5, '#c37b37')
  brass.addColorStop(0.76, '#ffe6a5')
  brass.addColorStop(1, '#a95826')

  ctx.lineWidth = 2
  ctx.save()
  ctx.translate(0, 17)
  disc(225, '#48251d')
  ctx.translate(0, -6)
  disc(225, '#864226', '#c08443')
  ctx.restore()
  disc(226, brass)
  disc(218, '#70341f')
  disc(209, '#34221c', gold)
  disc(189, brass)

  ctx.save()
  ctx.rotate(angle)
  ctx.textAlign = 'center'
  ctx.textBaseline = 'middle'
  ctx.font = 'bold 17px Georgia'
  ctx.lineWidth = 1
  for (const number of order) {
    ctx.beginPath()
    ctx.moveTo(0, 0)
    ctx.arc(0, 0, 185, -Math.PI / 2 - sector / 2, -Math.PI / 2 + sector / 2)
    ctx.closePath()
    ctx.fillStyle = number === 0 ? '#08734c' : redNumbers.includes(number) ? '#ad3022' : '#182422'
    ctx.fill()
    ctx.strokeStyle = gold
    ctx.stroke()
    ctx.fillStyle = '#fff5db'
    ctx.fillText(String(number), 0, -170)
    ctx.rotate(sector)
  }
  disc(155, '#00000035', gold)
  disc(130, brass)
  disc(121, '#773219', gold)
  ctx.fillStyle = '#e99e54'
  for (let i = 0; i < 72; i++) {
    ctx.fillRect(-0.75, -116, 1.5, i % 2 ? 18 : 37)
    ctx.rotate(turn / 72)
  }
  disc(79, ink, gold)
  disc(71, brass)
  disc(57, '#9f3021')
  for (let i = 0; i < 4; i++) {
    ctx.rotate(turn / 4)
    ctx.fillStyle = gold
    ctx.fillRect(-5, 0, 10, 87)
    ctx.save()
    ctx.translate(0, 87)
    disc(10, gold)
    ctx.restore()
  }
  disc(31, brass)
  disc(18, '#fff1c7', '#935324')
  ctx.restore()

  ctx.translate(Math.sin(ballAngle) * radius, -Math.cos(ballAngle) * radius)
  ctx.scale(1, 1 / 0.82)
  const pearl = ctx.createRadialGradient(-3, -4, 1, 0, 0, 10)
  pearl.addColorStop(0, '#ffffff')
  pearl.addColorStop(0.65, '#fff5d5')
  pearl.addColorStop(1, '#bda079')
  ctx.shadowColor = '#1e120f'
  ctx.shadowBlur = 7
  ctx.shadowOffsetY = 4
  disc(10, pearl, '#52301f')
  ctx.shadowColor = 'transparent'
}

function spin(number: number) {
  const start = position
  const target = -order.indexOf(number) * sector
  const travel = 2 * turn + ((target - start + turn) % turn)
  position = target
  return animate(3200, (t) => {
    const remaining = travel * (1 - t) ** 2
    const flight = Math.min(1, t / 0.86)
    const ball = 4 * turn * (1 - flight) ** 2 - remaining * flight ** 8
    const rise = Math.min(1, t / 0.1)
    const drop = Math.max(0, (flight - 0.68) / 0.32)
    const radius = pocket + (track - pocket) * rise * (1 - drop ** 2)
    draw(start + travel - remaining, ball, radius)
  })
}

onMounted(() => draw(0, 0, pocket))
defineExpose({ spin })
</script>

<template>
  <canvas ref="wheel" width="1200" height="828" aria-hidden="true"></canvas>
</template>

<style scoped>
canvas {
  display: block;
  position: relative;
  width: 100%;
  height: auto;
  filter: drop-shadow(0 10px 6px #03241c99);
}
</style>
