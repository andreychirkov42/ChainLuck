import { computed, ref } from 'vue'

export type Game = {
  id: 'coin' | 'dice' | 'roulette'
  name: string
  image: string
  suit: string
  rules: string
  options: readonly [string, string]
  action: string
}

type Round = {
  game: string
  choice: string
  stake: number
  result: string
  change: number
}

const initialBalance = 1000
export const redNumbers = [1, 3, 5, 7, 9, 12, 14, 16, 18, 19, 21, 23, 25, 27, 30, 32, 34, 36]
export const stakes = [25, 50, 100, 250]
export const balance = ref(initialBalance)
export const balanceText = computed(() => balance.value.toLocaleString('ru-RU') + ' фишек')
export const rounds = ref<Round[]>([])

function draw(game: Game) {
  const random = Math.random()
  if (game.id === 'coin') {
    const outcome = game.options[random < 0.5 ? 0 : 1]
    return { outcome, result: outcome }
  }
  if (game.id === 'dice') {
    const number = Math.floor(random * 6) + 1
    return { outcome: game.options[number <= 3 ? 0 : 1], result: 'Выпало ' + number, die: number }
  }
  const number = Math.floor(random * 37)
  if (number === 0) return { outcome: null, result: 'Ноль', sector: number }
  const outcome = game.options[redNumbers.includes(number) ? 0 : 1]
  return { outcome, result: number + ' · ' + outcome, sector: number }
}

export function play(game: Game, choice: string, stake: number) {
  if (!stakes.includes(stake) || stake > balance.value || !game.options.includes(choice)) return
  const { outcome, result, die, sector } = draw(game)
  const change = choice === outcome ? stake : -stake
  balance.value += change
  const round = { game: game.name, choice, stake, result, change }
  rounds.value.unshift(round)
  return { ...round, die, sector }
}

export function restart() {
  if (balance.value !== 0) return
  balance.value = initialBalance
  rounds.value = []
}
