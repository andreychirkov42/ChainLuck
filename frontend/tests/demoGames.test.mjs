import assert from 'node:assert/strict'
import test from 'node:test'
import { playDemoRound } from '../src/demoGames.ts'

test('coin rounds apply one stake of net gain or loss', () => {
  const win = playDemoRound('coin', 'heads', 25, 100, () => 0)
  assert.deepEqual(win, {
    gameId: 'coin',
    outcome: 'Выпал орёл',
    stake: 25,
    change: 25,
    balance: 125,
  })

  const loss = playDemoRound('coin', 'heads', 25, 100, () => 0.9)
  assert.equal(loss?.balance, 75)
})

test('dice faces 3 and 4 belong to different ranges', () => {
  assert.equal(playDemoRound('dice', 'low', 1, 100, () => 0.4)?.change, 1)
  assert.equal(playDemoRound('dice', 'high', 1, 100, () => 0.55)?.change, 1)
})

test('roulette zero loses for both colors and numbered colors pay correctly', () => {
  assert.equal(playDemoRound('roulette', 'red', 4, 10, () => 0)?.change, -4)
  assert.equal(playDemoRound('roulette', 'black', 4, 10, () => 0)?.change, -4)
  assert.equal(playDemoRound('roulette', 'red', 4, 10, () => 1.5 / 37)?.change, 4)
  assert.equal(playDemoRound('roulette', 'black', 4, 10, () => 2.5 / 37)?.change, 4)
})

test('invalid choices and stakes never update the balance', () => {
  const draw = () => assert.fail('invalid rounds must not draw an outcome')

  assert.equal(playDemoRound('coin', 'high', 1, 100, draw), null)
  for (const stake of [0, -1, 1.5, 101]) {
    assert.equal(playDemoRound('coin', 'heads', stake, 100, draw), null)
  }
  assert.equal(playDemoRound('coin', 'heads', 251, 300, draw), null)
})
