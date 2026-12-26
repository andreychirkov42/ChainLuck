<script setup lang="ts">
import { onMounted, onUnmounted, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { formatEther } from 'ethers'
import { chip } from '../contractRounds'
import { connected, connection } from '../useContractGame'
import { readHistory, type HistoryRow } from '../betHistory'
import { formatChips, rounds } from '../demo'
import BetRefund from './BetRefund.vue'

defineEmits<{ close: [] }>()
const dialog = useTemplateRef<HTMLDialogElement>('history')
const rows = shallowRef<HistoryRow[]>([])
const loading = ref(false)
const failed = ref(false)
let revision = 0

async function load() {
  const session = connection.value
  const current = ++revision
  rows.value = []
  failed.value = false
  loading.value = !!session
  if (!session) return
  try {
    const history = await readHistory(session.provider, session.account)
    if (current === revision && connection.value === session) rows.value = history
  } catch {
    if (current === revision) failed.value = true
  } finally {
    if (current === revision) loading.value = false
  }
}

watch(connection, load, { immediate: true, flush: 'sync' })
onMounted(() => dialog.value?.showModal())
onUnmounted(() => {
  revision++
})
</script>

<template>
  <dialog ref="history" aria-labelledby="history-title" @close="$emit('close')">
    <div class="heading">
      <h2 id="history-title" tabindex="-1" autofocus>
        {{ connected ? 'История ставок' : 'История за сеанс' }}
      </h2>
      <button type="button" aria-label="Закрыть историю" @click="dialog?.close()">×</button>
    </div>
    <template v-if="connected">
      <div v-if="connection" class="toolbar">
        <span :title="connection.account"
          >{{ connection.account.slice(0, 6) }}…{{ connection.account.slice(-4) }} · Сеть
          31337</span
        >
        <button type="button" :aria-disabled="loading" @click="!loading && load()">Обновить</button>
      </div>
      <div role="status">
        <p v-if="!connection">Для истории контракта выбери сеть 31337.</p>
        <p v-else-if="loading">Читаем события контракта…</p>
        <p v-else-if="failed" class="loss">
          Не удалось загрузить историю. Проверь подключение к Anvil и попробуй ещё раз.
        </p>
        <p v-else-if="!rows.length">У этого аккаунта пока нет ставок.</p>
      </div>
      <p v-if="rows.length" class="unit">
        Суммы в фишках. Знак + или − показывает изменение баланса.
      </p>
      <ol v-if="rows.length" class="bets" aria-label="Ставки от новых к старым">
        <li v-for="row in rows" :key="row.id">
          <div class="line">
            <strong>{{ row.game }} · №{{ row.id }}</strong>
            <b v-if="row.status === 'settled' && row.verified" :class="{ loss: row.change < 0n }"
              >{{ row.change > 0n ? '+' : '' }}{{ row.change.toLocaleString('ru-RU') }}</b
            >
            <b v-else-if="row.status === 'pending'">Раунд не завершён</b>
            <b v-else-if="row.status === 'refunded'">Ставка возвращена</b>
            <b v-else class="loss">Проверка не пройдена</b>
          </div>
          <div>Ставка {{ row.stake.toLocaleString('ru-RU') }} · {{ row.choice }}</div>
          <template v-if="row.status === 'settled'">
            <div v-if="row.verified">
              Результат — {{ row.expected.draw.result }} · Выплата
              {{ (row.payout / chip).toLocaleString('ru-RU') }}
            </div>
            <details>
              <summary>{{ row.verified ? 'Проверка пройдена' : 'Посмотреть расхождения' }}</summary>
              <ul>
                <li>
                  {{
                    row.hashOk
                      ? 'Хеш опубликован до ставки и совпал с хешем секрета.'
                      : 'Публикация хеша до ставки или совпадение секрета не подтверждены.'
                  }}
                </li>
                <li>
                  Расчётный исход — {{ row.expected.draw.result }}.
                  {{ row.resultOk ? 'Совпадает с контрактом.' : 'Не совпадает с контрактом.' }}
                </li>
                <li>
                  Расчётная выплата — {{ (row.expected.payout / chip).toLocaleString('ru-RU') }}.
                  {{ row.payoutOk ? 'Совпадает с контрактом.' : 'Не совпадает с контрактом.' }}
                </li>
              </ul>
              <dl>
                <dt>Блоки открытия, ставки и расчёта</dt>
                <dd>{{ row.openingBlock ?? '—' }} → {{ row.block }} → {{ row.endBlock }}</dd>
                <dt>Опубликованный хеш</dt>
                <dd>{{ row.commitment ?? 'Нет события открытия' }}</dd>
                <dt>Секрет крупье</dt>
                <dd>{{ row.secret }}</dd>
                <dt>Хеш раскрытого секрета</dt>
                <dd>{{ row.expected.secretHash }}</dd>
                <dt>Сид игрока</dt>
                <dd>{{ row.seed }}</dd>
                <dt>Хеш для расчёта исхода</dt>
                <dd>{{ row.expected.digest }}</dd>
                <dt>Выплата по контракту</dt>
                <dd>{{ formatEther(row.payout) }} ETH</dd>
                <template v-if="row.openingTx">
                  <dt>Транзакция открытия</dt>
                  <dd>{{ row.openingTx }}</dd>
                </template>
                <dt>Транзакция ставки</dt>
                <dd>{{ row.tx }}</dd>
                <dt>Транзакция раскрытия</dt>
                <dd>{{ row.endTx }}</dd>
              </dl>
            </details>
          </template>
          <BetRefund v-else-if="row.status === 'pending'" :row="row" @returned="load" />
          <details v-if="row.status !== 'settled'">
            <summary>Транзакции</summary>
            <dl>
              <dt>Ставка</dt>
              <dd>{{ row.tx }}</dd>
              <template v-if="row.status === 'refunded'"
                ><dt>Возврат</dt>
                <dd>{{ row.endTx }}</dd></template
              >
            </dl>
          </details>
        </li>
      </ol>
    </template>
    <p v-else-if="!rounds.length">
      Локальных раундов пока нет. Для истории контракта подключи MetaMask.
    </p>
    <ol v-else reversed>
      <li v-for="(round, index) in rounds" :key="rounds.length - index">
        <strong>{{ round.game }} · {{ round.choice }}</strong>
        <div>Ставка {{ round.stake }} · {{ round.result }}</div>
        <b :class="{ loss: round.change < 0 }"
          >{{ round.change > 0 ? '+' : '' }}{{ formatChips(round.change) }}</b
        >
      </li>
    </ol>
    <form method="dialog"><button>Вернуться в зал</button></form>
  </dialog>
</template>

<style scoped>
dialog {
  width: min(36rem, 92%);
  font-variant-numeric: tabular-nums;
}
.heading {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: start;
  gap: 0.5rem;
}
.heading button {
  background: transparent;
  border: 0;
  min-width: 44px;
  min-height: 44px;
  font-size: 1.75rem;
  line-height: 1;
  cursor: pointer;
}
.toolbar,
.line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 0.25rem 0.75rem;
}
.toolbar {
  margin-top: 1rem;
}
.toolbar button {
  background: transparent;
  border: 1px solid currentColor;
  padding: 0.45rem 0.8rem;
  cursor: pointer;
}
.toolbar button[aria-disabled='true'] {
  cursor: wait;
}
.unit {
  font-size: 0.92rem;
}
.bets {
  list-style: none;
  padding: 0;
}
.bets > li {
  padding-block: 0.85rem;
  border-top: 1px solid #96733d70;
}
.bets > li + li {
  margin: 0;
}
.line {
  font-size: 1.12rem;
  margin-bottom: 0.3rem;
}
.loss {
  color: var(--color-accent);
}
summary {
  cursor: pointer;
  padding: 0.5rem 0;
  text-decoration: underline;
  text-underline-offset: 0.2em;
}
ul {
  padding-left: 1.25rem;
}
dl {
  background: #eae5d5;
  padding: 1rem;
  margin: 0.5rem 0;
}
dt {
  font-weight: 600;
}
dd {
  margin: 0;
  font: 0.88rem/1.5 monospace;
  overflow-wrap: anywhere;
  user-select: all;
}
dd + dt {
  margin-top: 0.7rem;
}
</style>
