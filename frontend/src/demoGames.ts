export const initialBalance = 1_000
export const maxStake = 250

export const games = {
  coin: {
    title: 'Монетка',
    subtitle: 'Орёл или решка',
    detail: 'Выбери сторону монеты.',
    theme: 'theme-coin',
    choices: [
      { id: 'heads', label: 'Орёл' },
      { id: 'tails', label: 'Решка' },
    ],
    size: 2,
  },
  dice: {
    title: 'Кости',
    subtitle: 'Два диапазона',
    detail: 'Угадай, в какой диапазон попадёт число от 1 до 6.',
    theme: 'theme-dice',
    choices: [
      { id: 'low', label: '1–3' },
      { id: 'high', label: '4–6' },
    ],
    size: 6,
  },
  roulette: {
    title: 'Рулетка',
    subtitle: 'Красное или чёрное',
    detail: 'Выбери цвет. При зелёном нуле ставка на любой цвет проигрывает.',
    theme: 'theme-roulette',
    choices: [
      { id: 'red', label: 'Красное' },
      { id: 'black', label: 'Чёрное' },
    ],
    size: 37,
  },
} as const

export type GameId = keyof typeof games

export type DemoRound = {
  gameId: GameId
  outcome: string
  stake: number
  change: number
  balance: number
}

const redNumbers = new Set([1, 3, 5, 7, 9, 12, 14, 16, 18, 19, 21, 23, 25, 27, 30, 32, 34, 36])

function resolveOutcome(gameId: GameId, index: number) {
  switch (gameId) {
    case 'coin':
      return index === 0
        ? { choice: 'heads', label: 'Выпал орёл' }
        : { choice: 'tails', label: 'Выпала решка' }
    case 'dice': {
      const face = index + 1
      return { choice: face <= 3 ? 'low' : 'high', label: 'Выпало число ' + face }
    }
    case 'roulette': {
      if (index === 0) return { choice: 'green', label: '0 · зелёное' }
      const red = redNumbers.has(index)
      return { choice: red ? 'red' : 'black', label: index + (red ? ' · красное' : ' · чёрное') }
    }
  }
}

export function playDemoRound(
  gameId: GameId,
  choice: string,
  stake: number,
  balance: number,
  random: () => number = Math.random,
): DemoRound | null {
  const game = games[gameId]
  if (
    !Number.isInteger(stake) ||
    stake < 1 ||
    stake > Math.min(balance, maxStake) ||
    !game.choices.some((option) => option.id === choice)
  ) {
    return null
  }

  const outcome = resolveOutcome(gameId, Math.floor(random() * game.size))
  const change = outcome.choice === choice ? stake : -stake

  return { gameId, outcome: outcome.label, stake, change, balance: balance + change }
}
