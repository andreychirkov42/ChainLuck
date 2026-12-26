<script setup lang="ts">
import { onMounted, useTemplateRef } from 'vue'
import { useAnimation } from '../useAnimation'

type Vector = [number, number, number]

const canvas = useTemplateRef<HTMLCanvasElement>('dice')
const { animate, loop, stop } = useAnimation()
const halfSize = 74
const quarter = Math.PI / 2
const poses: Record<number, [number, number]> = {
  1: [0, 0],
  2: [quarter, 0],
  3: [0, -quarter],
  4: [0, quarter],
  5: [-quarter, 0],
  6: [2 * quarter, 0],
}
let face = 5

function rotate(a: number, b: number, angle: number) {
  const cos = Math.cos(angle)
  const sin = Math.sin(angle)
  return [a * cos - b * sin, a * sin + b * cos] as const
}

function drawFace(ctx: CanvasRenderingContext2D, number: number, light: number) {
  const paint = ctx.createLinearGradient(-60, -74, 40, 74)
  paint.addColorStop(0, light > 0.4 ? '#ff9757' : light < 0 ? '#a93724' : '#ee5436')
  paint.addColorStop(1, light > 0.4 ? '#cf3820' : light < 0 ? '#651813' : '#96261c')
  ctx.beginPath()
  ctx.roundRect(-halfSize, -halfSize, halfSize * 2, halfSize * 2, 9)
  ctx.fillStyle = paint
  ctx.fill()
  ctx.strokeStyle = '#ffb779'
  ctx.lineWidth = 2
  ctx.stroke()

  function pip(x: number, y: number) {
    ctx.beginPath()
    ctx.arc(x, y, 13, 0, Math.PI * 2)
    ctx.fillStyle = '#722118'
    ctx.fill()
    ctx.beginPath()
    ctx.arc(x, y + 2, 11, 0, Math.PI * 2)
    ctx.fillStyle = '#fff1cf'
    ctx.fill()
  }
  if (number % 2) pip(0, 0)
  if (number >= 2) {
    pip(-40, -40)
    pip(40, 40)
  }
  if (number >= 4) {
    pip(-40, 40)
    pip(40, -40)
  }
  if (number === 6) {
    pip(-40, 0)
    pip(40, 0)
  }
}

function draw(pitch: number, roll: number, height: number) {
  const ctx = canvas.value?.getContext('2d')
  if (!ctx) return

  function project(x: number, y: number, z: number): Vector {
    const [vertical, depth] = rotate(y, z, pitch)
    const [side, up] = rotate(x, vertical, roll)
    const [horizontal, forward] = rotate(side, depth, 0.58)
    const [screenY, screenZ] = rotate(up, forward, -0.91)
    return [horizontal, screenY, screenZ]
  }

  const right = project(1, 0, 0)
  const down = project(0, 1, 0)
  const front = project(0, 0, 1)

  ctx.setTransform(2, 0, 0, 2, 600, 414)
  ctx.clearRect(-300, -207, 600, 414)
  ctx.beginPath()
  ctx.ellipse(0, 141, 118 - height * 36, 24 - height * 9, 0, 0, Math.PI * 2)
  ctx.fillStyle = `rgba(0, 18, 14, ${0.46 - 0.28 * height})`
  ctx.fill()
  ctx.translate(0, 16 - 90 * height)

  const side = (normal: Vector, u: Vector, v: Vector, number: number) => {
    const [x, y, z] = normal
    if (Math.abs(z) < 0.001) return
    const sign = Math.sign(z)
    ctx.save()
    ctx.transform(u[0], u[1], v[0], v[1], sign * x * halfSize, sign * y * halfSize)
    drawFace(ctx, sign > 0 ? number : 7 - number, -sign * (y + 0.5 * x))
    ctx.restore()
  }

  side(right, front, down, 3)
  side(down, right, front, 6)
  side(front, right, down, 2)
}

function bounce(t: number) {
  if (t < 0.68) return (4 * t * (0.68 - t)) / 0.68 ** 2
  if (t < 0.9) return (0.22 * 4 * (t - 0.68) * (0.9 - t)) / 0.22 ** 2
  return (0.04 * 4 * (t - 0.9) * (1 - t)) / 0.1 ** 2
}

let flight: Vector | undefined
function reset() {
  stop()
  flight = undefined
  draw(...poses[face]!, 0)
}
function wait(speed = 1) {
  const [x, z] = poses[face]!
  loop((seconds) => {
    const t = seconds * speed
    const turn = Math.PI * 2
    flight = [x - ((t * 12) % turn), z - ((t * 7) % turn), 0.8 * Math.abs(Math.sin(t * 4))]
    draw(...flight)
  })
}
function roll(result: number) {
  const moving = !!flight
  const [fromX, fromZ, height] = flight ?? [...poses[face]!, 0]
  flight = undefined
  const [toX, toZ] = poses[result]!
  face = result
  const turn = 2 * Math.PI
  function travel(delta: number, turns: number) {
    return moving ? turn + (((delta % turn) + turn) % turn) : delta + turns * turn
  }
  const pitch = travel(fromX - toX, 2)
  const tilt = travel(fromZ - toZ, 1)
  return animate(moving ? 950 : 1350, (t) => {
    const remaining = (1 - t) ** 1.65
    draw(
      toX + pitch * remaining,
      toZ + tilt * remaining,
      height * (1 - t) + (1 - height) * bounce(t),
    )
  })
}

onMounted(() => draw(...poses[face]!, 0))
defineExpose({ roll, wait, reset })
</script>

<template>
  <canvas ref="dice" width="1200" height="828" aria-hidden="true"></canvas>
</template>

<style scoped>
canvas {
  display: block;
  position: relative;
  width: 100%;
  height: auto;
}
</style>
