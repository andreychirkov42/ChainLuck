import {
  Interface,
  getAddress,
  hexlify,
  isHexString,
  keccak256,
  randomBytes,
  type Eip1193Provider,
} from 'ethers'
import { computed, onUnmounted, ref, shallowRef } from 'vue'
import { outcomeFor, multiplier, type Game } from './demo'

type Connection = {
  provider: Eip1193Provider
  account: string
  refresh: () => void
}

export const connection = shallowRef<Connection>()
export const contractChips = ref<bigint>()
export const refreshingChips = ref(false)
export const connected = ref(false)

const abi = new Interface([
  'function roundCount() view returns(uint256)',
  'function bets(uint256) view returns(address player,uint256 amount,bytes32 playerSeed,uint256 deadline,uint8 status,uint8 game,uint8 choice)',
  'function commitments(uint256) view returns(bytes32)',
  'function placeBet(uint256,bytes32,uint8,uint8,uint256)',
  'event RoundSettled(uint256 indexed roundId,address indexed player,bytes32 secret,uint256 payout,uint8 game,uint8 result)',
])
const codes = { coin: [0, 0], roulette: [1, 2], dice: [2, 5] } as const
const chip = 10n ** 15n
const address = import.meta.env.VITE_CASINO_ADDRESS
type Ticket = {
  id: string
  seed: string
  choice: string
  stake: number
  block: string
  hash?: string
}

type StorageUpdate = { bet: Ticket; cancelled: boolean }
const updates = new Map<string, StorageUpdate>()

function flush(key: string) {
  const update = updates.get(key)
  if (!update) return
  const raw = sessionStorage.getItem(key)
  if (raw === null || JSON.parse(raw).seed === update.bet.seed) {
    if (update.cancelled) sessionStorage.removeItem(key)
    else sessionStorage.setItem(key, JSON.stringify(update.bet))
  }
  updates.delete(key)
}

export async function readRpc(provider: Eip1193Provider, method: string, params: unknown[] = []) {
  let timer: number | undefined
  try {
    return await Promise.race([
      provider.request({ method, params }),
      new Promise<never>((_, reject) => {
        timer = window.setTimeout(() => reject(new Error()), 10000)
      }),
    ])
  } finally {
    window.clearTimeout(timer)
  }
}

export function useContractGame(game: Game) {
  const session = connection.value
  const [kind, offset] = codes[game.id]
  const key = 'chainluck:bet:31337:' + address + ':' + session?.account + ':' + game.id
  const notice = ref('')
  const busy = ref(false)
  const ticket = shallowRef<Ticket>()
  const unreadable = ref(false)
  const waiting = computed(() => !!ticket.value || unreadable.value)
  let active = true
  onUnmounted(() => {
    active = false
  })

  function restore() {
    const waitingBeforeRestore = waiting.value
    try {
      const cancelled = updates.get(key)?.cancelled
      flush(key)
      const data = sessionStorage.getItem(key)
      const saved: Ticket | undefined = data === null ? undefined : JSON.parse(data)
      if (
        saved !== undefined &&
        (!saved ||
          !/^[1-9]\d*$/.test(saved.id) ||
          !isHexString(saved.seed, 32) ||
          !game.options.includes(saved.choice) ||
          !Number.isSafeInteger(saved.stake) ||
          saved.stake < 1 ||
          !isHexString(saved.block) ||
          (saved.hash !== undefined && !isHexString(saved.hash, 32)))
      )
        throw new Error()
      ticket.value = saved
      unreadable.value = false
      if (!saved && waitingBeforeRestore)
        notice.value = cancelled ? 'Ставка отменена.' : 'Нет ожидающей ставки.'
      if (saved)
        notice.value = 'Раунд №' + saved.id + ' · ' + saved.choice + ' · ставка ' + saved.stake
    } catch {
      unreadable.value = true
      notice.value = 'Не удалось прочитать сохранённую ставку.'
    }
  }
  if (session) restore()

  function clear(text: string) {
    sessionStorage.removeItem(key)
    ticket.value = undefined
    notice.value = text
  }

  function current() {
    return active && session !== undefined && session === connection.value
  }

  async function rpc(method: string, params: unknown[] = []) {
    if (!session || !current()) throw new Error()
    const result = await readRpc(session.provider, method, params)
    if (!current()) throw new Error()
    return result
  }

  async function call(name: string, args: unknown[] = []) {
    const data = abi.encodeFunctionData(name, args)
    const result = await rpc('eth_call', [{ to: getAddress(address), data }, 'latest'])
    return abi.decodeFunctionResult(name, result)
  }

  async function submit(player: Connection, choice: string, stake: number) {
    notice.value = 'Ищем открытый раунд…'
    const [last] = await call('roundCount')
    const searchDepth = 10n
    let id = BigInt(last)
    for (; id > 0n && id > last - searchDepth; id--) {
      if ((await call('bets', [id])).status === 0n) break
    }
    if (id === 0n || id <= last - searchDepth) {
      notice.value = 'Нет свободных раундов. Проверь запуск крупье.'
      return
    }
    const block = await rpc('eth_blockNumber')
    const seed = hexlify(randomBytes(32))
    const data = abi.encodeFunctionData('placeBet', [
      id,
      seed,
      kind,
      offset + game.options.indexOf(choice),
      stake,
    ])
    const tx = { from: player.account, to: getAddress(address), data, chainId: '0x7a69' }
    await rpc('eth_call', [tx, 'latest'])
    const [accounts, chain] = await Promise.all([rpc('eth_accounts'), rpc('eth_chainId')])
    if (!current() || BigInt(chain) !== 31337n || getAddress(accounts[0]) !== player.account)
      throw new Error()
    const bet: Ticket = { id: String(id), seed, choice, stake, block }
    if (sessionStorage.getItem(key) !== null) {
      restore()
      return
    }
    sessionStorage.setItem(key, JSON.stringify(bet))
    ticket.value = bet
    notice.value = 'Подтверди ставку в MetaMask.'
    try {
      const hash = await player.provider.request({ method: 'eth_sendTransaction', params: [tx] })
      if (!isHexString(hash, 32)) throw new Error()
      ticket.value = { ...bet, hash }
      updates.set(key, { bet: ticket.value, cancelled: false })
    } catch (reason) {
      if ((reason as { code?: number })?.code === 4001) {
        updates.set(key, { bet, cancelled: true })
        flush(key)
        ticket.value = undefined
        notice.value = 'Ставка отменена.'
        return
      }
      throw reason
    }
    flush(key)
    return ticket.value
  }

  async function check(player: Connection, bet: Ticket, onAccepted: () => void) {
    notice.value = 'Раунд №' + bet.id + ' · ожидаем подтверждение ставки…'
    const accepted = !!bet.hash
    if (accepted) onAccepted()
    const deadline = performance.now() + 45000
    let refreshed = false
    while (performance.now() < deadline && current()) {
      flush(key)
      const state = await call('bets', [bet.id])
      if (state.status !== 0n && state.playerSeed === bet.seed) {
        if (
          state.player !== player.account ||
          state.game !== BigInt(kind) ||
          state.choice !== BigInt(offset + game.options.indexOf(bet.choice)) ||
          state.amount !== BigInt(bet.stake) * chip
        )
          throw new Error()
        if (state.status === 3n) {
          clear('Ставка возвращена.')
          player.refresh()
          return
        }
        if (state.status === 2n) {
          const topics = abi.encodeFilterTopics('RoundSettled', [bet.id, player.account])
          const logs = await rpc('eth_getLogs', [
            { address, topics, fromBlock: bet.block, toBlock: 'latest' },
          ])
          if (
            logs.length !== 1 ||
            logs[0].removed ||
            getAddress(logs[0].address) !== getAddress(address)
          )
            throw new Error()
          const event = abi.parseLog(logs[0])?.args
          const [commitment] = await call('commitments', [bet.id])
          if (
            !event ||
            event.roundId !== BigInt(bet.id) ||
            event.player !== player.account ||
            event.game !== BigInt(kind) ||
            keccak256(event.secret) !== commitment
          )
            throw new Error()
          const random = BigInt(keccak256(event.secret + bet.seed.slice(2)))
          const result = outcomeFor(game, random)
          const payout =
            result.outcome === bet.choice ? bet.stake * multiplier(game, bet.choice) : 0
          if (
            event.result !== BigInt(offset + game.options.indexOf(result.outcome)) ||
            event.payout !== BigInt(payout) * chip
          )
            throw new Error()
          clear('')
          player.refresh()
          return {
            ...result,
            game: game.name,
            choice: bet.choice,
            stake: bet.stake,
            change: payout - bet.stake,
            id: bet.id,
          }
        }
        if (!refreshed) {
          refreshed = true
          if (!accepted) onAccepted()
          player.refresh()
          notice.value = 'Раунд №' + bet.id + ' · ждём раскрытия секрета крупье…'
        }
      } else {
        const saved = sessionStorage.getItem(key)
        if (saved === null || JSON.parse(saved).seed !== bet.seed) {
          restore()
          if (!waiting.value) notice.value ||= 'Нет ожидающей ставки.'
          return
        }
        const hash = JSON.parse(saved).hash
        if (hash) {
          const receipt = await rpc('eth_getTransactionReceipt', [hash])
          if (
            receipt?.transactionHash?.toLowerCase() === hash.toLowerCase() &&
            receipt.status === '0x0' &&
            getAddress(receipt.from) === player.account &&
            getAddress(receipt.to) === getAddress(address)
          ) {
            clear('Контракт отклонил ставку. Проверь баланс и доступность раунда.')
            player.refresh()
            return
          }
        }
      }
      await new Promise((resolve) => window.setTimeout(resolve, 500))
    }
    notice.value = 'Раунд №' + bet.id + ' пока не завершён. Проверь статус позже.'
  }

  async function playContract(choice: string, stake: number, onAccepted: () => void) {
    if (!session || !current() || busy.value) return
    busy.value = true
    try {
      const checking = waiting.value
      restore()
      if (checking && !waiting.value) return
      if (unreadable.value) return
      const bet = ticket.value ?? (await submit(session, choice, stake))
      if (bet && current()) return await check(session, bet, onAccepted)
    } catch {
      notice.value = updates.get(key)?.cancelled
        ? 'Ставка отменена. Повтори проверку для очистки записи.'
        : ticket.value
          ? 'Статус ставки неизвестен. Проверь раунд ещё раз.'
          : 'Не удалось подготовить ставку. Проверь сеть, баланс и банк казино.'
    } finally {
      busy.value = false
    }
  }
  return { notice, busy, waiting, playContract, ticket }
}
