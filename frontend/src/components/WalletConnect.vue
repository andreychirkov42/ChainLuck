<script setup lang="ts">
import { Interface, formatEther, getAddress, type Eip1193Provider } from 'ethers'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'

import { connected, connection, contractChips, readRpc, refreshingChips } from '../useContractGame'
import { rounds } from '../demo'
import ChipCashier from './ChipCashier.vue'

type Provider = Eip1193Provider & {
  on(event: string, handler: (value: unknown) => void): void
  removeListener(event: string, handler: (value: unknown) => void): void
}

const emit = defineEmits<{ chips: [value: string | undefined] }>()
const casinoAddress = import.meta.env.VITE_CASINO_ADDRESS
const casino = new Interface(['function chips(address) view returns (uint256)'])
const chipsAvailable = contractChips
const weiAvailable = ref<bigint>()
const refreshingEther = ref(false)
const chipBalance = ref('')
const localChain = 31337n
const chainId = '0x' + localChain.toString(16)
const account = ref('')
const chain = ref<bigint>()
const walletBalance = ref('')
const exactBalance = ref<string>()

watch([account, chain], () => {
  rounds.value = []
})

watch([account, chain, chipBalance], () => {
  emit(
    'chips',
    !account.value
      ? undefined
      : chain.value === localChain
        ? chipBalance.value
        : 'Нужна сеть 31337',
  )
})

let etherTimer: number | undefined
let chipTimer: number | undefined
let balanceRevision = 0

function updateBalances() {
  if (!connection.value || !wallet || !account.value || chain.value !== localChain) return
  cancelBalanceReads()
  refreshingChips.value = true
  refreshingEther.value = true
  void readEther(wallet, account.value, balanceRevision)
  void readChips(wallet, account.value, balanceRevision)
}

function cancelBalanceReads() {
  balanceRevision++
  window.clearTimeout(etherTimer)
  window.clearTimeout(chipTimer)
}

function resetBalances() {
  cancelBalanceReads()
  refreshingChips.value = false
  refreshingEther.value = false
  chipsAvailable.value = undefined
  weiAvailable.value = undefined
  exactBalance.value = undefined
  walletBalance.value = ''
  chipBalance.value = 'Проверяем фишки…'
}

async function readChips(provider: Provider, address: string, version: number) {
  try {
    const data = casino.encodeFunctionData('chips', [address])
    const result = await readRpc(provider, 'eth_call', [
      { to: getAddress(casinoAddress), data },
      'latest',
    ])
    if (version !== balanceRevision) return
    if (typeof result !== 'string' || !/^0x[0-9a-f]{64}$/i.test(result)) throw new Error()
    const [chips] = casino.decodeFunctionResult('chips', result)
    chipsAvailable.value = chips
    chipBalance.value = 'Фишки в контракте: ' + chips.toLocaleString('ru-RU')
  } catch {
    if (version !== balanceRevision) return
    chipsAvailable.value = undefined
    chipBalance.value = 'Фишки недоступны'
  }
  if (version === balanceRevision) {
    refreshingChips.value = false
    chipTimer = window.setTimeout(() => readChips(provider, address, version), 10000)
  }
}

function etherText(wei: bigint) {
  return formatEther(wei).replace(/\.0$/, '').replace('.', ',') + ' ETH'
}

async function readEther(provider: Provider, address: string, version: number) {
  try {
    const value = await readRpc(provider, 'eth_getBalance', [address, 'latest'])
    if (version !== balanceRevision) return
    const wei = parseQuantity(value)
    weiAvailable.value = wei
    const step = 10n ** 14n
    const rounded = ((wei + step / 2n) / step) * step
    exactBalance.value = etherText(wei)
    walletBalance.value = wei > 0n && rounded === 0n ? '< 0,0001 ETH' : etherText(rounded)
  } catch {
    if (version !== balanceRevision) return
    weiAvailable.value = undefined
    exactBalance.value = undefined
    walletBalance.value = 'Баланс недоступен'
  }
  refreshingEther.value = false
  etherTimer = window.setTimeout(() => readEther(provider, address, version), 10000)
}

type WalletAction = 'connect' | 'switch'
const pending = ref<WalletAction>()
const error = ref('')
const network = computed(() => {
  if (chain.value === undefined) return ''
  if (chain.value === localChain) return 'Локальная сеть · 31337'
  return `Сеть ${chain.value} · нужна 31337`
})

let wallet: Provider | undefined
let revision = 0
let attempt = 0

function disconnect() {
  attempt++
  pending.value = undefined
  reset()
}

function reset() {
  connected.value = false
  connection.value = undefined
  resetBalances()
  revision++
  account.value = ''
  chain.value = undefined
  error.value = ''
}

function accountsChanged(accounts: unknown) {
  if (Array.isArray(accounts) && accounts.length === 0) {
    if (pending.value === 'switch') disconnect()
    else reset()
    return
  }
  void refresh()
}

function parseQuantity(id: unknown) {
  if (typeof id !== 'string' || !/^0x[0-9a-f]+$/i.test(id)) throw new Error()
  return BigInt(id)
}

async function refresh() {
  if (!wallet) return
  connection.value = undefined
  resetBalances()
  const current = ++revision
  try {
    const [accounts, id] = await Promise.all([
      wallet.request({ method: 'eth_accounts' }),
      wallet.request({ method: 'eth_chainId' }),
    ])
    if (current !== revision) return
    if (!Array.isArray(accounts)) {
      throw new Error()
    }
    account.value = accounts.length ? getAddress(accounts[0]) : ''
    connected.value = !!account.value
    chain.value = parseQuantity(id)
    error.value = ''
    if (account.value && chain.value === localChain) {
      connection.value = { provider: wallet, account: account.value, refresh: updateBalances }
      walletBalance.value = 'Запрашиваем баланс…'
      updateBalances()
    }
  } catch {
    if (current !== revision) return
    reset()
    error.value = 'Не удалось прочитать данные MetaMask. Повтори подключение.'
  }
}

function errorCode(reason: unknown) {
  return (reason as { code?: number } | null)?.code
}

async function switchNetwork(provider: Provider, current: number) {
  const request = { method: 'wallet_switchEthereumChain', params: [{ chainId }] }
  try {
    await provider.request(request)
  } catch (reason) {
    if (current !== attempt || errorCode(reason) !== 4902) throw reason
    await provider.request({
      method: 'wallet_addEthereumChain',
      params: [
        {
          chainId,
          chainName: 'ChainLuck Local',
          rpcUrls: ['http://127.0.0.1:8545'],
          nativeCurrency: { name: 'Ether', symbol: 'ETH', decimals: 18 },
        },
      ],
    })
    if (current !== attempt) return
    const id = await provider.request({ method: 'eth_chainId' })
    if (current === attempt && parseQuantity(id) !== localChain) await provider.request(request)
  }
}

async function requestWallet(action: WalletAction) {
  const switching = action === 'switch'
  if (pending.value) return
  if (!wallet) {
    error.value = 'MetaMask не найден. Проверь расширение и обнови страницу.'
    return
  }
  const current = ++attempt
  revision++
  pending.value = action
  error.value = ''
  try {
    if (switching) await switchNetwork(wallet, current)
    else await wallet.request({ method: 'eth_requestAccounts' })
    if (current !== attempt) return
    await refresh()
  } catch (reason) {
    if (current !== attempt) return
    revision++
    const code = errorCode(reason)
    error.value =
      code === 4001
        ? switching
          ? 'Смена сети отменена.'
          : 'Подключение отменено.'
        : code === -32002
          ? 'Открой ожидающий запрос в MetaMask.'
          : switching
            ? 'Не удалось сменить сеть. Проверь, запущен ли Anvil.'
            : 'Не удалось подключить MetaMask.'
  } finally {
    if (current === attempt) pending.value = undefined
  }
}

function discover(event: Event) {
  const detail = (event as CustomEvent<{ info: { rdns: string }; provider: Provider }>).detail
  if (wallet || detail?.info?.rdns !== 'io.metamask') return
  if (
    typeof detail.provider?.request !== 'function' ||
    typeof detail.provider.on !== 'function' ||
    typeof detail.provider.removeListener !== 'function'
  )
    return
  wallet = detail.provider
  wallet.on('accountsChanged', accountsChanged)
  wallet.on('chainChanged', refresh)
  wallet.on('connect', refresh)
  wallet.on('disconnect', disconnect)
  void refresh()
}

onMounted(() => {
  window.addEventListener('eip6963:announceProvider', discover)
  window.dispatchEvent(new Event('eip6963:requestProvider'))
})

onUnmounted(() => {
  reset()
  attempt++
  revision++
  window.removeEventListener('eip6963:announceProvider', discover)
  wallet?.removeListener('accountsChanged', accountsChanged)
  wallet?.removeListener('chainChanged', refresh)
  wallet?.removeListener('connect', refresh)
  wallet?.removeListener('disconnect', disconnect)
  wallet = undefined
})
</script>

<template>
  <div class="wallet">
    <strong v-if="account" :title="account"
      >{{ account.slice(0, 6) }}…{{ account.slice(-4) }}</strong
    >
    <button v-else type="button" :disabled="!!pending" @click="requestWallet('connect')">
      {{ pending ? 'Подтверди в MetaMask…' : 'Подключить MetaMask' }}
    </button>
    <button
      v-if="account && chain !== localChain"
      type="button"
      :disabled="!!pending"
      @click="requestWallet('switch')"
    >
      {{ pending ? 'Подтверди в MetaMask…' : 'Сменить сеть' }}
    </button>
    <span v-if="walletBalance" class="wallet-balance" :title="exactBalance" role="status">{{
      walletBalance
    }}</span>
    <ChipCashier
      v-if="wallet && account && chain === localChain"
      :key="account"
      :provider="wallet"
      :account="account"
      :casino-address="casinoAddress"
      :chain-id="chainId"
      :chips="chipsAvailable"
      :wei="weiAvailable"
      :refreshing="refreshingChips || refreshingEther"
      @confirmed="updateBalances"
    />
    <small role="status">{{ error || (account ? network : '') }}</small>
  </div>
</template>

<style scoped>
.wallet {
  display: grid;
  gap: 3px;
  max-width: 100%;
  text-align: center;
  font-variant-numeric: tabular-nums;
}
.wallet-balance {
  max-width: 16rem;
  overflow-wrap: anywhere;
  font-weight: 600;
}
button {
  background: var(--color-gold);
  color: var(--color-ink);
  padding: 10px 16px;
  border: none;
  border-radius: 5px;
  min-height: 44px;
  font-weight: 600;
  cursor: pointer;
}
button:focus-visible {
  outline-color: var(--color-paper);
}
button:disabled {
  cursor: wait;
}
small {
  color: var(--color-gold);
  max-width: 16rem;
}
</style>
