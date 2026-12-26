pragma solidity ^0.8.10;

library GameLogic {

    uint internal constant CHIP_VALUE = 0.0001 ether;
    uint private constant SCALE = 100;
    uint private constant COIN_RATE = 195;
    uint private constant COLOR_RATE = 200;
    uint private constant ZERO_RATE = 3600;
    uint private constant DICE_RATE = 235;
    uint private constant SEVEN_RATE = 585;

    enum GameType {
        COIN_FLIP,
        ROULETTE,
        DICE
    }

    enum BetChoice {
        HEADS,
        TAILS,
        RED,
        BLACK,
        ZERO,
        UNDER_SEVEN,
        OVER_SEVEN,
        EXACT_SEVEN
    }

    function gameFor(BetChoice _choice) internal pure returns (GameType) {
        if (_choice == BetChoice.HEADS || _choice == BetChoice.TAILS) return GameType.COIN_FLIP;
        if (_choice == BetChoice.RED || _choice == BetChoice.BLACK || _choice == BetChoice.ZERO) {
            return GameType.ROULETTE;
        }
        return GameType.DICE;
    }

    function outcome(GameType _game, uint _randomNumber) internal pure returns (BetChoice) {
        if (_game == GameType.COIN_FLIP) return coinFlip(_randomNumber);
        if (_game == GameType.ROULETTE) return roulette(_randomNumber);
        return dice(_randomNumber);
    }

    function coinFlip(uint _randomNumber) internal pure returns (BetChoice) {
        return _randomNumber % 2 == 0 ? BetChoice.HEADS : BetChoice.TAILS;
    }

    function roulette(uint _randomNumber) internal pure returns (BetChoice) {
        uint number = _randomNumber % 37;
        if (number == 0) return BetChoice.ZERO;

        bool oddIsRed = number <= 10 || (number >= 19 && number <= 28);
        bool isOdd = number % 2 == 1;
        return isOdd == oddIsRed ? BetChoice.RED : BetChoice.BLACK;
    }

    function dice(uint _randomNumber) internal pure returns (BetChoice) {
        uint first = _randomNumber % 6 + 1;
        uint second = (_randomNumber / 6) % 6 + 1;
        uint sum = first + second;

        if (sum < 7) return BetChoice.UNDER_SEVEN;
        if (sum > 7) return BetChoice.OVER_SEVEN;
        return BetChoice.EXACT_SEVEN;
    }

    function maxPayout(BetChoice _choice, uint _amount) internal pure returns (uint) {
        uint stake = _amount / CHIP_VALUE;
        uint payoutChips = stake * _rate(_choice) / SCALE;
        return payoutChips * CHIP_VALUE;
    }

    function _rate(BetChoice _choice) private pure returns (uint) {
        if (_choice == BetChoice.HEADS || _choice == BetChoice.TAILS) return COIN_RATE;
        if (_choice == BetChoice.RED || _choice == BetChoice.BLACK) return COLOR_RATE;
        if (_choice == BetChoice.ZERO) return ZERO_RATE;
        if (_choice == BetChoice.EXACT_SEVEN) return SEVEN_RATE;
        return DICE_RATE;
    }
}
