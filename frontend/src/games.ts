import coin from './assets/coin.png'
import dice from './assets/dice.png'
import roulette from './assets/roulette.png'

export const games = [
  {
    id: 'roulette',
    suit: '♦',
    name: 'Рулетка',
    image: roulette,
    options: ['Красное', 'Чёрное', 'Ноль'],
    summary: 'Цвет или ноль',
    action: 'Крутить',
    rules:
      'Выбери красное, чёрное или ноль. Если шарик остановится на нуле, выиграет только ставка на ноль.',
  },
  {
    id: 'coin',
    suit: '♠',
    name: 'Монетка',
    image: coin,
    options: ['Орёл', 'Решка'],
    summary: 'Орёл или решка',
    action: 'Подбросить',
    rules: 'Выбери сторону монеты. Если после броска она окажется сверху, ты выиграешь.',
  },
  {
    id: 'dice',
    suit: '♣',
    name: 'Кости',
    image: dice,
    options: ['Меньше 7', 'Больше 7', 'Ровно 7'],
    summary: 'Сумма двух костей',
    action: 'Бросить кости',
    rules:
      'Угадай, какой будет сумма очков на двух кубиках — меньше семи, больше семи или ровно семь.',
  },
] as const
