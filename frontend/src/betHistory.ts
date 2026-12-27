import { getAddress, isHexString, type Eip1193Provider } from 'ethers'
import { abi, address, calculateRound, chip, codes } from './contractRounds'
import { games } from './games'
import { readRpc } from './useContractGame'

const playerEvents = ['BetPlaced', 'RoundSettled', 'BetRefunded']

type Log = {
  address: string
  blockNumber: string
  logIndex: string
  transactionHash: string
  topics: string[]
  data: string
  removed: boolean
}

function decode(log: Log) {
  if (
    log.removed ||
    getAddress(log.address) !== getAddress(address) ||
    !isHexString(log.transactionHash, 32) ||
    !isHexString(log.blockNumber) ||
    !isHexString(log.logIndex)
  )
    throw new Error()
  const event = abi.parseLog(log)
  if (!event || !event.args.roundId) throw new Error()
  return {
    name: event.name,
    args: event.args,
    id: String(event.args.roundId),
    block: BigInt(log.blockNumber),
    index: BigInt(log.logIndex),
    tx: log.transactionHash,
  }
}

type Entry = ReturnType<typeof decode>

function before(a: Entry, b: Entry) {
  return a.block === b.block ? a.index < b.index : a.block < b.block
}

function describe(bet: Entry, opening?: Entry, end?: Entry) {
  const game = games.find((item) => BigInt(codes[item.id][0]) === bet.args.game)
  if (!game) throw new Error()
  const choice = game.options[Number(bet.args.choice) - codes[game.id][1]]
  const amount: bigint = bet.args.amount
  if (!choice || amount <= 0n || amount % chip !== 0n) throw new Error()
  const base = {
    id: bet.id,
    game: game.name,
    choice,
    stake: amount / chip,
    tx: bet.tx,
    block: bet.block,
  }
  if (!end)
    return {
      ...base,
      status: 'pending' as const,
      deadline: BigInt(bet.args.deadline),
      seed: String(bet.args.playerSeed),
      gameId: game.id,
    }
  if (!before(bet, end)) throw new Error()
  if (end.name === 'BetRefunded') {
    if (end.args.amount !== amount) throw new Error()
    return { ...base, status: 'refunded' as const, endTx: end.tx }
  }
  const seed: string = bet.args.playerSeed
  const secret: string = end.args.secret
  const payout: bigint = end.args.payout
  const expected = calculateRound(game, choice, amount, secret, seed)
  const commitment: string | undefined = opening?.args.commitment
  const hashOk = !!opening && before(opening, bet) && commitment === expected.secretHash
  const resultOk = end.args.game === bet.args.game && end.args.result === expected.code
  const payoutOk = payout === expected.payout
  const verified = hashOk && resultOk && payoutOk
  return {
    ...base,
    status: 'settled' as const,
    verified,
    hashOk,
    resultOk,
    payoutOk,
    seed,
    secret,
    commitment,
    expected,
    openingBlock: opening?.block,
    openingTx: opening?.tx,
    endBlock: end.block,
    endTx: end.tx,
    payout,
    change: (payout - amount) / chip,
  }
}

export type HistoryRow = ReturnType<typeof describe>

export async function readHistory(provider: Eip1193Provider, account: string) {
  const contract = getAddress(address)
  const [chain, toBlock] = await Promise.all([
    readRpc(provider, 'eth_chainId'),
    readRpc(provider, 'eth_blockNumber'),
  ])
  if (BigInt(chain) !== 31337n || !isHexString(toBlock)) throw new Error()
  const snapshotBlock = BigInt(toBlock)
  async function events(topics: unknown[]) {
    const logs: Log[] = await readRpc(provider, 'eth_getLogs', [
      { address: contract, fromBlock: '0x0', toBlock, topics },
    ])
    const entries = logs.map(decode)
    if (entries.some((entry) => entry.block > snapshotBlock)) throw new Error()
    return entries
  }
  const data = abi.encodeFunctionData('CHIP_VALUE')
  const price = await readRpc(provider, 'eth_call', [{ to: contract, data }, toBlock])
  if (abi.decodeFunctionResult('CHIP_VALUE', price)[0] !== chip) throw new Error()
  const player = getAddress(account)
  const topics = abi.encodeFilterTopics('BetPlaced', [null, player])
  const entries = await events([
    playerEvents.map((name) => abi.getEvent(name)!.topicHash),
    null,
    topics[2],
  ])
  if (!entries.length) {
    const code = await readRpc(provider, 'eth_getCode', [contract, toBlock])
    if (!isHexString(code) || code === '0x') throw new Error()
    return []
  }
  const bets = new Map<string, Entry>()
  const ends = new Map<string, Entry>()
  for (const entry of entries) {
    if (entry.args.player !== player || !playerEvents.includes(entry.name)) throw new Error()
    const map = entry.name === 'BetPlaced' ? bets : ends
    if (map.has(entry.id)) throw new Error()
    map.set(entry.id, entry)
  }
  for (const id of ends.keys()) if (!bets.has(id)) throw new Error()
  const openings = new Map<string, Entry>()
  const opened = await events(abi.encodeFilterTopics('RoundOpened', [[...bets.keys()]]))
  for (const entry of opened) {
    if (entry.name !== 'RoundOpened' || !bets.has(entry.id) || openings.has(entry.id))
      throw new Error()
    openings.set(entry.id, entry)
  }
  return [...bets.values()]
    .sort((a, b) => (before(a, b) ? 1 : -1))
    .map((bet) => describe(bet, openings.get(bet.id), ends.get(bet.id)))
}
