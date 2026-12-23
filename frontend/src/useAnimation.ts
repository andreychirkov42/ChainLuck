import { onUnmounted } from 'vue'

export function useAnimation() {
  let cancel: (() => void) | undefined
  onUnmounted(() => cancel?.())

  return function animate(durationMs: number, draw: (progress: number) => void) {
    cancel?.()
    const motion = window.matchMedia('(prefers-reduced-motion: reduce)')
    const started = performance.now()
    return new Promise<boolean>((resolve) => {
      let frame = 0
      cancel = () => {
        cancelAnimationFrame(frame)
        cancel = undefined
        resolve(false)
      }

      function tick(now: number) {
        const t = motion.matches ? 1 : Math.min(1, Math.max(0, now - started) / durationMs)
        draw(t)
        if (t < 1) frame = requestAnimationFrame(tick)
        else {
          cancel = undefined
          resolve(true)
        }
      }
      tick(started)
    })
  }
}
