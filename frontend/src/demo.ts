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
export const minimumStake = 20
export const stakes = [minimumStake, 25, 50, 100, 250]
export const balance = ref(initialBalance)
export const balanceText = computed(() => formatChips(balance.value))
export const rounds = ref<Round[]>([])

const plurals = new Intl.PluralRules('ru')

export function formatChips(amount: number) {
  const form = plurals.select(amount)
  const unit = form === 'one' ? 'фишка' : form === 'few' ? 'фишки' : 'фишек'
  return amount.toLocaleString('ru-RU') + ' ' + unit
}

export function stakeError(stake: number, rate: number, available = balance.value) {
  if (!Number.isSafeInteger(stake) || stake < minimumStake)
    return 'Введи целое число от ' + minimumStake + '.'
  if (stake > available) return 'Ставка превышает баланс.'
  const payout = Number(payoutChips(BigInt(stake), rate))
  if (!Number.isSafeInteger(payout) || !Number.isSafeInteger(available - stake + payout))
    return 'Слишком большая сумма для расчёта. Уменьши ставку.'
  return ''
}

export function payoutRate(game: Game, choice: string) {
  if (game.id === 'coin') return 195
  if (game.id === 'dice') return choice === game.options[2] ? 585 : 235
  return choice === game.options[2] ? 3600 : 200
}

export function payoutChips(stake: bigint, rate: number) {
  return (stake * BigInt(rate)) / 100n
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
  const rate = payoutRate(game, choice)
  if (!game.options.includes(choice) || stakeError(stake, rate)) return
  const possibilities = { coin: 2, dice: 36, roulette: 37 }
  const { outcome, result, dice, sector } = outcomeFor(
    game,
    BigInt(Math.floor(Math.random() * possibilities[game.id])),
  )
  const payout = choice === outcome ? Number(payoutChips(BigInt(stake), rate)) : 0
  const change = payout - stake
  balance.value += change
  const round = { game: game.name, choice, stake, result, change }
  rounds.value.unshift(round)
  return { ...round, dice, sector, id: String(rounds.value.length) }
}

export function restart() {
  if (balance.value >= minimumStake) return
  balance.value = initialBalance
  rounds.value = []
}
