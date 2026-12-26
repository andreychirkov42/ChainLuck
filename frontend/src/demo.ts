import { computed, ref } from 'vue'

export type Game = {
  name: string
  image: string
  suit: string
  rules: string
  action: string
} & (
  | { id: 'coin'; options: readonly [string, string] }
  | { id: 'dice' | 'roulette'; options: readonly [string, string, string] }
)

type Round = {
  game: string
  choice: string
  stake: number
  result: string
  id?: string
  change: number
}

const initialBalance = 1000
export const redNumbers = [1, 3, 5, 7, 9, 12, 14, 16, 18, 19, 21, 23, 25, 27, 30, 32, 34, 36]
export const stakes = [25, 50, 100, 250]
export const balance = ref(initialBalance)
export const balanceText = computed(() => formatChips(balance.value))
export const rounds = ref<Round[]>([])

const plurals = new Intl.PluralRules('ru')

export function formatChips(amount: number) {
  const form = plurals.select(amount)
  const unit = form === 'one' ? 'фишка' : form === 'few' ? 'фишки' : 'фишек'
  return amount.toLocaleString('ru-RU') + ' ' + unit
}

export function stakeError(stake: number, factor: number, available = balance.value) {
  if (!Number.isSafeInteger(stake) || stake < 1) return 'Введи целое число от 1.'
  if (stake > available) return 'Ставка превышает баланс.'
  if (
    !Number.isSafeInteger(stake * factor) ||
    !Number.isSafeInteger(available - stake + stake * factor)
  )
    return 'Слишком большая сумма для расчёта. Уменьши ставку.'
  return ''
}

export function multiplier(game: Game, choice: string) {
  if (game.id === 'roulette' && choice === game.options[2]) return 36
  if (game.id === 'dice' && choice === game.options[2]) return 5
  return 2
}

export function outcomeFor(game: Game, random: bigint) {
  if (game.id === 'coin') {
    const outcome = game.options[random % 2n === 0n ? 0 : 1]
    return { outcome, result: outcome }
  }
  if (game.id === 'dice') {
    const pair = Number(random % 36n)
    const first = (pair % 6) + 1
    const second = Math.floor(pair / 6) + 1
    const sum = first + second
    const outcome = game.options[sum < 7 ? 0 : sum > 7 ? 1 : 2]
    return { outcome, result: `${first} + ${second} = ${sum}`, dice: [first, second] as const }
  }
  const number = Number(random % 37n)
  if (number === 0) return { outcome: game.options[2], result: 'Ноль', sector: number }
  const outcome = game.options[redNumbers.includes(number) ? 0 : 1]
  return { outcome, result: number + ' · ' + outcome, sector: number }
}

export function play(game: Game, choice: string, stake: number) {
  const factor = multiplier(game, choice)
  if (!game.options.includes(choice) || stakeError(stake, factor)) return
  const possibilities = { coin: 2, dice: 36, roulette: 37 }
  const { outcome, result, dice, sector } = outcomeFor(
    game,
    BigInt(Math.floor(Math.random() * possibilities[game.id])),
  )
  const payout = choice === outcome ? stake * factor : 0
  const change = payout - stake
  balance.value += change
  const round = { game: game.name, choice, stake, result, change }
  rounds.value.unshift(round)
  return { ...round, dice, sector, id: String(rounds.value.length) }
}

export function restart() {
  if (balance.value !== 0) return
  balance.value = initialBalance
  rounds.value = []
}
