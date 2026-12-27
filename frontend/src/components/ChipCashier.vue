<script setup lang="ts">
import { Interface, formatEther, getAddress, toQuantity, type Eip1193Provider } from 'ethers'
import { computed, onBeforeUnmount, useTemplateRef } from 'vue'

import { chip as price } from '../contractRounds'
import { useChipOperation } from '../useChipOperation'

const props = defineProps<{
  provider: Eip1193Provider
  account: string
  casinoAddress: string
  chainId: string
  chips: bigint | undefined
  wei: bigint | undefined
  refreshing: boolean
}>()
const emit = defineEmits<{ confirmed: [] }>()
const casino = new Interface([
  'function CHIP_VALUE() view returns (uint256)',
  'function deposit() payable',
  'function withdraw(uint256)',
  'event Deposited(address indexed player, uint256 amount)',
  'event Withdrawn(address indexed player, uint256 amount)',
])
const dialog = useTemplateRef<HTMLDialogElement>('dialog')
const {
  depositing,
  input,
  busy,
  message,
  hash,
  pending,
  save,
  finish,
  retryStorage,
  readFailed,
  cleanupFailed,
} = useChipOperation(props.chainId, props.account, props.casinoAddress)
let opening = 0
let cancelChecks: (() => void) | undefined
function onClose() {
  opening++
  cancelChecks?.()
  if (!pending.value && message.value === 'Проверяем данные…') message.value = ''
}
const amount = computed(() => (/^\d{1,64}$/.test(input.value) ? BigInt(input.value) : 0n))
const value = computed(() => amount.value * price)
const validation = computed(() => {
  if (props.refreshing || props.chips === undefined || props.wei === undefined)
    return 'Дождись обновления балансов.'
  if (!amount.value) return 'Введи целое число фишек от 1.'
  if (!depositing.value && amount.value > props.chips) return 'Недостаточно фишек.'
  if (props.wei === 0n || (depositing.value && value.value >= props.wei))
    return 'Недостаточно ETH. Оставь средства на комиссию.'
  return ''
})

let active = true
onBeforeUnmount(() => {
  active = false
  cancelChecks?.()
  dialog.value?.close()
})

function eth(wei: bigint) {
  return formatEther(wei).replace(/\.0$/, '').replace('.', ',') + ' ETH'
}

function clearResult() {
  message.value = ''
  hash.value = ''
}

async function submit() {
  if (!active || busy.value || pending.value || validation.value) return
  const session = opening
  const deposit = depositing.value
  const count = amount.value
  const { provider, account, chainId } = props
  busy.value = true
  clearResult()
  message.value = 'Проверяем данные…'
  try {
    const to = getAddress(props.casinoAddress)
    const data = deposit
      ? casino.encodeFunctionData('deposit')
      : casino.encodeFunctionData('withdraw', [count])
    const tx = { from: account, to, data, value: toQuantity(deposit ? count * price : 0n), chainId }
    let timer: number | undefined
    const [rate, chain, accounts] = await Promise.race([
      Promise.all([
        provider.request({
          method: 'eth_call',
          params: [{ to, data: casino.encodeFunctionData('CHIP_VALUE') }, 'latest'],
        }),
        provider.request({ method: 'eth_chainId' }),
        provider.request({ method: 'eth_accounts' }),
      ]),
      new Promise<never>((_, reject) => {
        cancelChecks = () => reject(new Error())
        timer = window.setTimeout(cancelChecks, 10000)
      }),
    ]).finally(() => {
      window.clearTimeout(timer)
      cancelChecks = undefined
    })
    if (!active || session !== opening || !dialog.value?.open) return
    if (typeof rate !== 'string' || casino.decodeFunctionResult('CHIP_VALUE', rate)[0] !== price) {
      message.value = 'Проверь курс контракта.'
      return
    }
    if (
      chain !== chainId ||
      !Array.isArray(accounts) ||
      getAddress(accounts[0]) !== account ||
      validation.value
    ) {
      message.value = 'Данные кошелька изменились. Проверь их перед повтором.'
      return
    }
    if (!save()) return
    message.value = 'Подтверди операцию в MetaMask.'
    const id = await provider.request({ method: 'eth_sendTransaction', params: [tx] })
    if (typeof id !== 'string' || !/^0x[0-9a-f]{64}$/i.test(id)) throw new Error()
    hash.value = id
    if (!save()) return
    message.value = 'Проверь статус отправленной операции.'
  } catch (reason) {
    if (!pending.value) {
      if (active && session === opening)
        message.value = 'Не удалось проверить данные. Запрос не отправлен.'
      return
    }
    const code = (reason as { code?: number } | null)?.code
    if (code === 4001) {
      finish('Операция отменена.')
    } else {
      message.value = 'Хеш не получен. Проверь историю MetaMask. Повторная отправка заблокирована.'
    }
    return
  } finally {
    busy.value = false
  }
  if (active && pending.value) await checkStatus()
}

async function checkStatus() {
  if (!active || busy.value || !pending.value || !hash.value) return
  const { provider, account, chainId } = props
  const id = hash.value
  const total = value.value
  const count = amount.value
  const deposit = depositing.value
  busy.value = true
  message.value = 'Ждём подтверждения в сети…'
  const deadline = Date.now() + 60000
  try {
    const to = getAddress(props.casinoAddress)
    while (active && Date.now() < deadline) {
      let timer: number | undefined
      const result = await Promise.race([
        Promise.all([
          provider.request({ method: 'eth_chainId' }),
          provider.request({ method: 'eth_getTransactionReceipt', params: [id] }),
        ]),
        new Promise<never>((_, reject) => {
          timer = window.setTimeout(reject, Math.min(10000, deadline - Date.now()))
        }),
      ]).finally(() => window.clearTimeout(timer))
      if (!active) break
      const [chain, receipt] = result
      if (chain !== chainId) throw new Error()
      if (receipt) {
        if (receipt.transactionHash?.toLowerCase() !== id.toLowerCase()) throw new Error()
        if (receipt.status === '0x0') {
          finish('Контракт отклонил операцию.')
          emit('confirmed')
          return
        }
        const event = casino.encodeEventLog(casino.getEvent(deposit ? 'Deposited' : 'Withdrawn')!, [
          account,
          total,
        ])
        if (
          receipt.status !== '0x1' ||
          !receipt.logs.some(
            (log: { address: string; data: string; topics: string[] }) =>
              getAddress(log.address) === to &&
              log.data === event.data &&
              log.topics.join() === event.topics.join(),
          )
        )
          throw new Error()
        finish((deposit ? 'Зачислено фишек: ' : 'Выведено фишек: ') + count.toLocaleString('ru-RU'))
        emit('confirmed')
        return
      }

      await new Promise((resolve) => window.setTimeout(resolve, 1000))
    }
    message.value = 'Подтверждения пока нет. Проверь статус ещё раз.'
  } catch {
    message.value = 'Статус неизвестен. Проверь статус ещё раз.'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <button class="open" type="button" aria-haspopup="dialog" @click="dialog?.showModal()">
    Касса
  </button>
  <dialog ref="dialog" aria-labelledby="cashier-title" @close="onClose">
    <div class="heading">
      <h2 id="cashier-title" tabindex="-1" autofocus>Касса</h2>
      <button type="button" aria-label="Закрыть кассу" @click="dialog?.close()">×</button>
    </div>
    <dl>
      <dt>В кошельке</dt>
      <dd>{{ wei === undefined ? '—' : eth(wei) }}</dd>
      <dt>В контракте</dt>
      <dd>{{ chips === undefined ? '—' : chips.toLocaleString('ru-RU') }}</dd>
    </dl>
    <form @submit.prevent="submit">
      <fieldset :disabled="busy || pending">
        <legend>Операция</legend>
        <label v-for="mode in [true, false]" :key="String(mode)">
          <input
            v-model="depositing"
            type="radio"
            name="operation"
            :value="mode"
            @change="clearResult"
          />
          {{ mode ? 'Пополнить' : 'Вывести' }}
        </label>
      </fieldset>
      <label for="chip-count">Количество фишек</label>
      <input
        id="chip-count"
        v-model.trim="input"
        type="text"
        inputmode="numeric"
        autocomplete="off"
        placeholder="1000"
        :disabled="busy || pending"
        aria-describedby="quote feedback"
        @input="clearResult"
      />
      <small>1 фишка = {{ eth(price) }}</small>
      <div id="quote">
        {{ depositing ? 'К оплате' : 'К получению' }} <strong>{{ eth(value) }}</strong>
      </div>
      <small>Комиссия сети оплачивается отдельно в ETH.</small>
      <p id="feedback" role="status">{{ message || (input ? validation : '') }}</p>
      <small v-if="hash">Хеш транзакции: {{ hash }}</small>
      <button
        v-if="readFailed || cleanupFailed"
        class="send"
        type="button"
        :disabled="busy"
        @click="retryStorage"
      >
        {{ readFailed ? 'Повторить чтение' : 'Повторить очистку' }}
      </button>
      <button
        v-else-if="pending"
        type="button"
        class="send"
        :disabled="busy || !hash"
        @click="checkStatus"
      >
        {{ busy ? 'Ожидание…' : hash ? 'Проверить статус' : 'Статус неизвестен' }}
      </button>
      <button v-else class="send" :disabled="busy || !!validation">
        {{
          busy ? 'Ожидание…' : depositing ? 'Пополнить через MetaMask' : 'Вывести через MetaMask'
        }}
      </button>
    </form>
  </dialog>
</template>

<style scoped>
.open {
  background: var(--color-gold);
  color: var(--color-ink);
  border: none;
  border-radius: 5px;
  font-weight: 600;
  min-height: 44px;
  cursor: pointer;
}
.open:focus-visible {
  outline-color: var(--color-paper);
}
dialog {
  text-align: left;
  overflow-wrap: anywhere;
}
.heading,
#quote,
fieldset {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.heading button {
  background: none;
  border: none;
  font-size: 1.75rem;
  cursor: pointer;
  min-width: 44px;
  min-height: 44px;
}
dl {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 0.5rem;
  padding-block: 1rem;
  border-block: 1px solid currentColor;
}
dd {
  text-align: right;
  margin: 0;
  font-weight: 600;
}
fieldset {
  border: 0;
  padding: 0;
  margin: 0 0 1rem;
  min-width: 0;
}
legend {
  font-weight: 600;
  padding: 0;
}
fieldset label {
  padding-block: 0.6rem;
  cursor: pointer;
}
input {
  accent-color: var(--color-pine);
}
#chip-count {
  display: block;
  width: 100%;
  margin: 0.3rem 0;
  padding: 0.6rem;
  border: 1px solid currentColor;
  background: transparent;
  font-size: 1.25rem;
}
#quote {
  margin-top: 1rem;
  font-size: 1.15rem;
}
.send {
  width: 100%;
  margin-top: 0.7rem;
  border-radius: 5px;
}
.send:disabled {
  opacity: 0.65;
  cursor: default;
}
#feedback {
  margin: 0.5rem 0;
  font-weight: 600;
}
@media (max-width: 26rem) {
  dl {
    grid-template-columns: 1fr;
  }
  dd {
    text-align: left;
  }
}
</style>
