# Запуск и проверка ChainLuck

[Главная](../README.md) · [Как устроен проект](architecture.md)

Понадобятся Git, PowerShell 7.1 или новее, Foundry 1.9.0, Go от 1.26.3, Node.js 22.18+ в ветке 22 либо 24.12+ и MetaMask. Используйте только тестовые аккаунты.

```powershell
git clone https://github.com/andreychirkov42/ChainLuck.git
Set-Location ChainLuck
forge --version
go version
node --version
npm.cmd --version
```

Откройте три терминала PowerShell в корне проекта. Первые два оставьте работать, пока проверяете сайт.

## Терминал 1. Сеть Anvil

```powershell
anvil --host 127.0.0.1 --port 8545 --chain-id 31337
```

Anvil выведет список тестовых аккаунтов. Аккаунт с индексом `(1)` будет крупье, а с аккаунта `(0)` отправьте игроку тестовые ETH.

## Терминал 2. Контракт и крупье

Разверните контракт от имени крупье и внесите в банк 100 тестовых ETH.

```powershell
Set-Location contracts
$rpc = 'http://127.0.0.1:8545'
if ((cast chain-id --rpc-url $rpc) -ne '31337') { throw 'Проверьте сеть Anvil' }
$accounts = cast rpc --rpc-url $rpc eth_accounts | ConvertFrom-Json
$dealer = $accounts[1]
forge build
$deployment = forge create src/ChainLuck.sol:ChainLuck --broadcast --unlocked --from $dealer --rpc-url $rpc --json | ConvertFrom-Json
$casino = $deployment.deployedTo
if ($casino -notmatch '^0x[0-9a-fA-F]{40}$') { throw 'Контракт не развёрнут' }
$casino
cast call $casino 'croupier()(address)' --rpc-url $rpc
cast send $casino 'fund()' --value 100ether --from $dealer --unlocked --rpc-url $rpc
cast balance $casino --ether --rpc-url $rpc
```

Скопируйте адрес контракта из `$casino` для терминала 3. Проверьте, что `croupier()` вернул адрес `$dealer`, а баланс банка равен 100 ETH.

В том же терминале запустите крупье. По запросу введите тестовый ключ **(1)** из раздела Private Keys в терминале 1. Не вводите ключ от своего кошелька.

```powershell
Set-Location ../backend
$env:CGO_ENABLED = '0'
$env:RPC_URL = $rpc
$env:CASINO_ADDRESS = $casino
$env:DB_PATH = "croupier-$casino.db"
$env:CROUPIER_PRIVATE_KEY = Read-Host 'Тестовый ключ Anvil (1)' -MaskInput
go run ./cmd/croupier contract
go run ./cmd/croupier worker
```

Дождитесь `action=opened`. Это означает, что крупье открыл раунд для ставок.

## Терминал 3. Кошелёк и сайт

Добавьте в MetaMask сеть **ChainLuck Local** с RPC `http://127.0.0.1:8545`, ID `31337` и валютой ETH. Выберите эту сеть и скопируйте публичный адрес игрока.

Если на этом адресе ещё нет тестовых ETH, отправьте ему 1 ETH из Anvil.

```powershell
$rpc = 'http://127.0.0.1:8545'
$accounts = cast rpc --rpc-url $rpc eth_accounts | ConvertFrom-Json
$player = Read-Host 'Публичный адрес игрока'
if ($player -notmatch '^0x[0-9a-fA-F]{40}$') { throw 'Проверьте адрес игрока' }
cast send $player --value 1ether --from $accounts[0] --unlocked --rpc-url $rpc
cast balance $player --ether --rpc-url $rpc
```

Запустите сайт. По запросу вставьте адрес контракта из терминала 2.

```powershell
Set-Location frontend
$env:VITE_CASINO_ADDRESS = Read-Host 'Адрес ChainLuck из терминала 2'
npm.cmd ci
npm.cmd run dev -- --host 127.0.0.1 --port 5173 --strictPort
```

Откройте [ChainLuck](http://127.0.0.1:5173) и подключите MetaMask. В шапке должна появиться сеть 31337.

## Проверка игры

1. В кассе введите `1000`. Стоимость пополнения — 0,1 ETH плюс комиссия сети.
2. Поставьте 25 фишек на монетку и подтвердите ставку. После раунда останется 975 фишек при проигрыше или 1 023 при выигрыше.
3. В «Истории» откройте подробности раунда и проверьте хеш, исход и выплату.
4. Выведите 500 фишек через кассу. На кошелёк вернётся 0,05 ETH за вычетом комиссии.

## Повторный запуск

Если остановили только крупье, в терминале 2 снова выполните `go run ./cmd/croupier worker` с той же базой. Если перезапустили Anvil без сохранения состояния, разверните контракт заново, укажите новое имя файла в `DB_PATH` и перезапустите сайт с актуальным адресом контракта. После полного сброса Anvil закройте старую вкладку ChainLuck и откройте сайт в новой вкладке, чтобы начать новую игровую сессию.

Не добавляйте в Git ключи и базу крупье. В `VITE_CASINO_ADDRESS` указывается только публичный адрес контракта.

## Тесты и сборка

Остановите Vite перед переустановкой зависимостей. Выполните команды из корня проекта в отдельном терминале.

```powershell
Set-Location contracts
forge build --force
forge test -vv
forge coverage --report summary --report lcov --report-file "$env:TEMP/chainluck-lcov.info"

Set-Location ../backend
$env:CGO_ENABLED = '0'
go test ./...

Set-Location ../frontend
npm.cmd ci
npm.cmd run lint
npm.cmd run format:check
npm.cmd run build
```

При открытии и обновлении PR в `main` и при отправке изменений в `main` [GitHub Actions](../.github/workflows/ci.yml) проверяет Go, фронтенд и контракты. Если тесты покрывают меньше 75% строк в `contracts/src`, проверка контрактов завершается ошибкой.
