import { onUnmounted } from 'vue'

export function useAnimation() {
  let cancel: (() => void) | undefined
  onUnmounted(() => cancel?.())

  function stop() {
    cancel?.()
  }

  function loop(draw: (seconds: number) => void) {
    stop()
    const motion = window.matchMedia('(prefers-reduced-motion: reduce)')
    const start = performance.now()
    let frame = 0
    function tick(now: number) {
      if (motion.matches) {
        stop()
        return
      }
      draw(Math.max(0, now - start) / 1000)
      frame = requestAnimationFrame(tick)
    }
    cancel = () => {
      cancelAnimationFrame(frame)
      cancel = undefined
    }
    tick(start)
  }

  function animate(durationMs: number, draw: (progress: number) => void) {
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
  return { animate, loop, stop }
}
