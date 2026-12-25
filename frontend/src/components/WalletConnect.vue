<script setup lang="ts">
import { formatEther, getAddress, type Eip1193Provider } from 'ethers'
import { computed, onMounted, onUnmounted, ref } from 'vue'

type Provider = Eip1193Provider & {
  on(event: string, handler: (value: unknown) => void): void
  removeListener(event: string, handler: (value: unknown) => void): void
}

const localChain = 31337n
const chainId = '0x' + localChain.toString(16)
const account = ref('')
const chain = ref<bigint>()
const walletBalance = ref('')
let balanceTimer: number | undefined
let balanceRevision = 0

function stopBalance() {
  balanceRevision++
  window.clearTimeout(balanceTimer)
  walletBalance.value = ''
}

async function updateBalance(provider: Provider, address: string, version: number) {
  try {
    const value = await provider.request({
      method: 'eth_getBalance',
      params: [address, 'latest'],
    })
    if (version !== balanceRevision) return
    const [whole, fraction] = formatEther(parseQuantity(value)).split('.')
    const digits = fraction?.replace(/0+$/, '')
    walletBalance.value = digits ? `${whole},${digits} ETH` : `${whole} ETH`
  } catch {
    if (version !== balanceRevision) return
    walletBalance.value = 'Баланс недоступен'
  }
  balanceTimer = window.setTimeout(() => updateBalance(provider, address, version), 10000)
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
  stopBalance()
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
  stopBalance()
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
    chain.value = parseQuantity(id)
    error.value = ''
    if (account.value && chain.value === localChain) {
      walletBalance.value = 'Запрашиваем баланс…'
      void updateBalance(wallet, account.value, balanceRevision)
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
  stopBalance()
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
    <span v-if="walletBalance" class="wallet-balance" role="status">{{ walletBalance }}</span>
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
