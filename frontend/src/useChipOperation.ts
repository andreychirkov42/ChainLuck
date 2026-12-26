import { reactive, toRefs } from 'vue'

function createOperation(key: string) {
  const state = reactive({
    depositing: true,
    input: '',
    busy: false,
    message: '',
    hash: '',
    pending: false,
    readFailed: false,
    cleanupFailed: false,
  })
  let outcome = ''

  function restore() {
    try {
      const raw = sessionStorage.getItem(key)
      if (raw === null) {
        state.readFailed = false
        state.pending = false
        state.message = ''
        return
      }
      const saved = JSON.parse(raw)
      if (
        !saved ||
        typeof saved.hash !== 'string' ||
        (saved.hash !== '' && !/^0x[0-9a-f]{64}$/i.test(saved.hash)) ||
        typeof saved.input !== 'string' ||
        !/^\d{1,64}$/.test(saved.input) ||
        BigInt(saved.input) === 0n ||
        typeof saved.depositing !== 'boolean'
      )
        throw new Error()

      state.hash = saved.hash
      state.input = saved.input
      state.depositing = saved.depositing
      state.pending = true
      state.readFailed = false
      state.message = saved.hash
        ? 'Проверь статус предыдущей операции.'
        : 'Хеш не получен. Проверь историю MetaMask. Повторная отправка заблокирована.'
    } catch {
      state.pending = true
      state.readFailed = true
      state.message = 'Не удалось прочитать предыдущую операцию. Отправка заблокирована.'
    }
  }

  function save() {
    try {
      const { hash, input, depositing } = state
      sessionStorage.setItem(key, JSON.stringify({ hash, input, depositing }))
      state.pending = true
      return true
    } catch {
      state.message = state.pending
        ? 'Не удалось обновить сохранённую операцию. Проверь MetaMask.'
        : 'Не удалось сохранить операцию. Запрос не отправлен.'
      return false
    }
  }

  function finish(result: string) {
    outcome = result
    try {
      sessionStorage.removeItem(key)
      if (state.hash) state.input = ''
      state.pending = false
      state.cleanupFailed = false
      state.message = result
    } catch {
      state.cleanupFailed = true
      state.message = result + ' Не удалось удалить запись во вкладке.'
    }
  }

  function retryStorage() {
    if (state.busy) return
    if (state.readFailed) restore()
    else if (state.cleanupFailed) finish(outcome)
  }

  restore()
  return { ...toRefs(state), save, finish, retryStorage }
}

const operations = new Map<string, ReturnType<typeof createOperation>>()

export function useChipOperation(chain: string, account: string, contract: string) {
  const key = ['cashier', chain, account, contract].join(':').toLowerCase()
  let operation = operations.get(key)
  if (!operation) {
    operation = createOperation(key)
    operations.set(key, operation)
  }
  return operation
}
