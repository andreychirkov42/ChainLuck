<script lang="ts">
const pendingUpdates = new Map<string, string | null>()
</script>

<script setup lang="ts">
import { onUnmounted, ref } from 'vue'
import { getAddress, isHexString } from 'ethers'
import type { HistoryRow } from '../betHistory'
import { abi, address, chip } from '../contractRounds'
import { clearRefundedTicket, connection, readRpc } from '../useContractGame'

const { row } = defineProps<{ row: Extract<HistoryRow, { status: 'pending' }> }>()
const emit = defineEmits<{ returned: [] }>()
const session = connection.value!
const contract = getAddress(address)
const key = ['chainluck:refund:31337', contract, session.account, row.tx].join(':')
const busy = ref(false)
const message = ref('')
const checking = ref(false)
const deadline = new Date(Number(row.deadline) * 1000).toLocaleString('ru-RU')
let active = true
onUnmounted(() => {
  active = false
})

function current() {
  return active && session === connection.value
}

function syncUpdate() {
  const hash = pendingUpdates.get(key)
  if (hash === undefined) return
  if (hash === null) sessionStorage.removeItem(key)
  else sessionStorage.setItem(key, hash)
  pendingUpdates.delete(key)
}

function saved() {
  syncUpdate()
  const value = sessionStorage.getItem(key)
  checking.value = value !== null
  return value
}

try {
  saved()
} catch {
  checking.value = true
}

async function rpc(method: string, params: unknown[] = []) {
  if (!current()) throw new Error()
  const result = await readRpc(session.provider, method, params)
  if (!current()) throw new Error()
  return result
}

async function submit() {
  const tx = {
    from: session.account,
    to: contract,
    chainId: '0x7a69',
    data: abi.encodeFunctionData('refund', [row.id]),
  }
  message.value = 'Проверяем срок и состояние ставки…'
  const data = abi.encodeFunctionData('bets', [row.id])
  const result = await rpc('eth_call', [{ to: contract, data }, 'latest'])
  const bet = abi.decodeFunctionResult('bets', result)
  if (
    bet.status !== 1n ||
    bet.player !== session.account ||
    bet.playerSeed !== row.seed ||
    bet.amount !== row.stake * chip ||
    bet.deadline !== row.deadline
  ) {
    message.value = 'Состояние ставки изменилось. Обнови историю.'
    return
  }
  const block = await rpc('eth_getBlockByNumber', ['pending', false])
  if (BigInt(block.timestamp) <= row.deadline) {
    message.value = 'Срок раскрытия в сети ещё не истёк.'
    return
  }
  if ((await rpc('eth_call', [tx, 'pending'])) !== '0x') throw new Error()
  const [accounts, chain] = await Promise.all([rpc('eth_accounts'), rpc('eth_chainId')])
  if (!current() || BigInt(chain) !== 31337n || getAddress(accounts[0]) !== session.account)
    throw new Error()
  if (saved() !== null) return
  sessionStorage.setItem(key, 'waiting')
  checking.value = true
  message.value = 'Подтверди возврат в MetaMask.'
  let hash: unknown
  try {
    hash = await session.provider.request({ method: 'eth_sendTransaction', params: [tx] })
  } catch (reason) {
    if ((reason as { code?: number })?.code !== 4001) throw reason
    pendingUpdates.set(key, null)
    syncUpdate()
    checking.value = false
    message.value = 'Возврат отменён.'
    return
  }
  if (!isHexString(hash, 32)) throw new Error()
  pendingUpdates.set(key, hash)
  syncUpdate()
  return hash
}

async function refund() {
  if (!current() || busy.value) return
  busy.value = true
  try {
    const retry = checking.value
    const stored = saved()
    if (retry && stored === null) {
      message.value = 'Нет ожидающего возврата.'
      return
    }
    const hash = stored ?? (await submit())
    if (!hash || !current()) return
    if (!isHexString(hash, 32)) {
      message.value = 'Проверь операцию в MetaMask и обнови историю.'
      return
    }
    message.value = 'Ждём подтверждения возврата…'
    const until = performance.now() + 30000
    while (current() && performance.now() < until) {
      const receipt = await rpc('eth_getTransactionReceipt', [hash])
      if (!receipt) {
        await new Promise((resolve) => window.setTimeout(resolve, 750))
        continue
      }
      if (
        receipt.transactionHash.toLowerCase() !== hash.toLowerCase() ||
        getAddress(receipt.from) !== session.account ||
        getAddress(receipt.to) !== contract ||
        BigInt(await rpc('eth_chainId')) !== 31337n ||
        !current()
      )
        throw new Error()
      if (receipt.status === '0x0') {
        sessionStorage.removeItem(key)
        checking.value = false
        message.value = 'Контракт отклонил возврат. Обнови историю.'
        return
      }
      if (receipt.status !== '0x1') throw new Error()
      for (const log of receipt.logs) {
        if (
          log.removed ||
          getAddress(log.address) !== contract ||
          log.transactionHash.toLowerCase() !== hash.toLowerCase()
        )
          continue
        const event = abi.parseLog(log)
        if (
          event?.name === 'BetRefunded' &&
          event.args.roundId === BigInt(row.id) &&
          event.args.player === session.account &&
          event.args.amount === row.stake * chip
        ) {
          session.refresh()
          try {
            clearRefundedTicket(session.account, row.gameId, row.id, row.seed)
            sessionStorage.removeItem(key)
          } finally {
            emit('returned')
          }
          return
        }
      }
      throw new Error()
    }
    message.value = 'Подтверждения пока нет. Проверь возврат позже.'
  } catch {
    message.value = checking.value
      ? 'Проверь статус в MetaMask и обнови историю.'
      : 'Не удалось проверить возврат. Проверь сеть и обнови историю.'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div>
    Срок раскрытия — до {{ deadline }}. После этого ставку можно вернуть на баланс казино, если
    крупье не раскрыл секрет.
  </div>
  <button type="button" :aria-disabled="busy" @click="refund">
    {{ checking ? 'Проверить возврат' : 'Вернуть ставку' }}
  </button>
  <div role="status">{{ message }}</div>
</template>

<style scoped>
button {
  margin-block: 0.5rem;
  padding: 0.6rem 1rem;
  color: var(--color-paper, white);
  background: var(--color-pine, #124535);
  border: 0;
  cursor: pointer;
}
button[aria-disabled='true'] {
  cursor: wait;
}
</style>
