import { Interface, keccak256, concat } from 'ethers'
import { outcomeFor, payoutRate, payoutChips, type Game } from './demo'

export const abi = new Interface([
  'function CHIP_VALUE() view returns(uint256)',
  'function roundCount() view returns(uint256)',
  'function refund(uint256)',
  'function bets(uint256) view returns(address player,uint256 amount,bytes32 playerSeed,uint256 deadline,uint8 status,uint8 game,uint8 choice)',
  'function commitments(uint256) view returns(bytes32)',
  'function placeBet(uint256,bytes32,uint8,uint8,uint256)',
  'event RoundOpened(uint256 indexed roundId,bytes32 commitment)',
  'event BetPlaced(uint256 indexed roundId,address indexed player,uint256 amount,bytes32 playerSeed,uint256 deadline,uint8 game,uint8 choice)',
  'event BetRefunded(uint256 indexed roundId,address indexed player,uint256 amount)',
  'event RoundSettled(uint256 indexed roundId,address indexed player,bytes32 secret,uint256 payout,uint8 game,uint8 result)',
])
export const codes = { coin: [0, 0], roulette: [1, 2], dice: [2, 5] } as const
export const chip = 10n ** 14n
export const address = import.meta.env.VITE_CASINO_ADDRESS

export function calculateRound(
  game: Game,
  choice: string,
  amount: bigint,
  secret: string,
  seed: string,
) {
  const digest = keccak256(concat([secret, seed]))
  const result = outcomeFor(game, BigInt(digest))
  const code = BigInt(codes[game.id][1] + game.options.indexOf(result.outcome))
  const payout =
    result.outcome === choice ? payoutChips(amount / chip, payoutRate(game, choice)) * chip : 0n
  return { draw: result, code, payout, digest, secretHash: keccak256(secret) }
}
