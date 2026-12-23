pragma solidity ^0.8.10;

import {Test} from "forge-std/Test.sol";
import {GameLogic} from "../src/GameLogic.sol";

contract GameLogicTest is Test {
    uint private constant STANDARD_MULTIPLIER = 2;
    uint private constant ZERO_MULTIPLIER = 36;
    uint private constant EXACT_SEVEN_MULTIPLIER = 5;
    uint private constant ROULETTE_POCKETS = 37;
    uint private constant DIE_SIDES = 6;
    uint private constant TARGET_SUM = 7;

    function testCoinFlip() public pure {
        assertTrue(GameLogic.coinFlip(0) == GameLogic.BetChoice.HEADS);
        assertTrue(GameLogic.coinFlip(1) == GameLogic.BetChoice.TAILS);
        assertTrue(GameLogic.coinFlip(2) == GameLogic.BetChoice.HEADS);
        assertTrue(GameLogic.coinFlip(type(uint).max) == GameLogic.BetChoice.TAILS);
    }

    function testAllRouletteNumbers() public pure {
        uint8[18] memory red = [1, 3, 5, 7, 9, 12, 14, 16, 18, 19, 21, 23, 25, 27, 30, 32, 34, 36];
        uint8[18] memory black = [2, 4, 6, 8, 10, 11, 13, 15, 17, 20, 22, 24, 26, 28, 29, 31, 33, 35];

        assertTrue(GameLogic.roulette(0) == GameLogic.BetChoice.ZERO);
        assertTrue(GameLogic.roulette(ROULETTE_POCKETS) == GameLogic.BetChoice.ZERO);
        for (uint i = 0; i < red.length; i++) {
            assertTrue(GameLogic.roulette(red[i]) == GameLogic.BetChoice.RED);
            assertTrue(GameLogic.roulette(black[i]) == GameLogic.BetChoice.BLACK);
        }
    }

    function testAllDicePairs() public pure {
        uint under;
        uint over;
        uint exact;

        for (uint first = 1; first <= DIE_SIDES; first++) {
            for (uint second = 1; second <= DIE_SIDES; second++) {
                uint index = (first - 1) + DIE_SIDES * (second - 1);
                GameLogic.BetChoice result = GameLogic.dice(index);
                if (first + second < TARGET_SUM) {
                    assertTrue(result == GameLogic.BetChoice.UNDER_SEVEN);
                    under++;
                } else if (first + second > TARGET_SUM) {
                    assertTrue(result == GameLogic.BetChoice.OVER_SEVEN);
                    over++;
                } else {
                    assertTrue(result == GameLogic.BetChoice.EXACT_SEVEN);
                    exact++;
                }
            }
        }

        assertEq(under, 15);
        assertEq(over, 15);
        assertEq(exact, 6);
    }

    function testFuzzPayouts(uint96 rawAmount) public pure {
        uint amount = uint(rawAmount);
        assertEq(GameLogic.maxPayout(GameLogic.BetChoice.HEADS, amount), STANDARD_MULTIPLIER * amount);
        assertEq(GameLogic.maxPayout(GameLogic.BetChoice.TAILS, amount), STANDARD_MULTIPLIER * amount);
        assertEq(GameLogic.maxPayout(GameLogic.BetChoice.RED, amount), STANDARD_MULTIPLIER * amount);
        assertEq(GameLogic.maxPayout(GameLogic.BetChoice.BLACK, amount), STANDARD_MULTIPLIER * amount);
        assertEq(GameLogic.maxPayout(GameLogic.BetChoice.ZERO, amount), ZERO_MULTIPLIER * amount);
        assertEq(GameLogic.maxPayout(GameLogic.BetChoice.UNDER_SEVEN, amount), STANDARD_MULTIPLIER * amount);
        assertEq(GameLogic.maxPayout(GameLogic.BetChoice.OVER_SEVEN, amount), STANDARD_MULTIPLIER * amount);
        assertEq(GameLogic.maxPayout(GameLogic.BetChoice.EXACT_SEVEN, amount), EXACT_SEVEN_MULTIPLIER * amount);
    }
}
