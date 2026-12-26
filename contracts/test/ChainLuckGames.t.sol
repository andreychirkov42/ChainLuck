pragma solidity ^0.8.10;

import {Test} from "forge-std/Test.sol";
import {ChainLuck} from "../src/ChainLuck.sol";
import {GameLogic as G} from "../src/GameLogic.sol";

contract ChainLuckGamesTest is Test {
    ChainLuck private casino;

    address private constant PLAYER = address(123);
    address private constant OTHER = address(456);
    bytes32 private constant SECRET = bytes32(0);
    bytes32 private constant SECOND_SECRET = bytes32(uint(1));
    bytes32 private constant THIRD_SECRET = bytes32(uint(2));

    bytes32 private constant DEFAULT_SEED = bytes32(0);
    bytes32 private constant HEADS_SEED = bytes32(uint(4));
    bytes32 private constant TAILS_SEED = bytes32(0);
    bytes32 private constant RED_SEED = bytes32(uint(1));
    bytes32 private constant BLACK_SEED = bytes32(uint(4));
    bytes32 private constant ZERO_SEED = bytes32(0);
    bytes32 private constant UNDER_SEVEN_SEED = bytes32(0);
    bytes32 private constant OVER_SEVEN_SEED = bytes32(uint(1));
    bytes32 private constant EXACT_SEVEN_SEED = bytes32(uint(5));

    uint private constant CHIP_VALUE = 0.0001 ether;
    uint private constant MIN_BET_CHIPS = 20;
    uint private constant REVEAL_WINDOW = 5 minutes;
    uint private constant INITIAL_BANK = 100 ether;
    uint private constant INITIAL_PLAYER_BALANCE = 5 ether;
    uint private constant GAME_COUNT = 3;
    uint private constant CHOICE_COUNT = 8;
    uint private constant SCALE = 100;
    uint private constant COIN_RATE = 195;
    uint private constant COLOR_RATE = 200;
    uint private constant DICE_RATE = 235;
    uint private constant ZERO_RATE = 3600;
    uint private constant SEVEN_RATE = 585;

    event BetPlaced(
        uint indexed roundId,
        address indexed player,
        uint amount,
        bytes32 playerSeed,
        uint deadline,
        G.GameType game,
        G.BetChoice choice
    );
    event RoundSettled(
        uint indexed roundId,
        address indexed player,
        bytes32 secret,
        uint payout,
        G.GameType game,
        G.BetChoice result
    );

    function setUp() public {
        casino = new ChainLuck();
        vm.deal(address(this), INITIAL_BANK);
        casino.fund{value: INITIAL_BANK}();
        vm.deal(PLAYER, INITIAL_PLAYER_BALANCE);
        vm.deal(OTHER, INITIAL_PLAYER_BALANCE);
    }

    function testCoinHeads() public {
        _checkRound(G.GameType.COIN_FLIP, G.BetChoice.HEADS, HEADS_SEED, G.BetChoice.HEADS, COIN_RATE);
    }

    function testCoinTails() public {
        _checkRound(G.GameType.COIN_FLIP, G.BetChoice.TAILS, TAILS_SEED, G.BetChoice.TAILS, COIN_RATE);
    }

    function testCoinLoss() public {
        _checkRound(G.GameType.COIN_FLIP, G.BetChoice.TAILS, HEADS_SEED, G.BetChoice.HEADS, COIN_RATE);
    }

    function testRouletteRed() public {
        _checkRound(G.GameType.ROULETTE, G.BetChoice.RED, RED_SEED, G.BetChoice.RED, COLOR_RATE);
    }

    function testRouletteBlack() public {
        _checkRound(G.GameType.ROULETTE, G.BetChoice.BLACK, BLACK_SEED, G.BetChoice.BLACK, COLOR_RATE);
    }

    function testRouletteZero() public {
        _checkRound(G.GameType.ROULETTE, G.BetChoice.ZERO, ZERO_SEED, G.BetChoice.ZERO, ZERO_RATE);
    }

    function testRouletteZeroLosesToRed() public {
        _checkRound(G.GameType.ROULETTE, G.BetChoice.ZERO, RED_SEED, G.BetChoice.RED, ZERO_RATE);
    }

    function testRouletteRedLosesToZero() public {
        _checkRound(G.GameType.ROULETTE, G.BetChoice.RED, ZERO_SEED, G.BetChoice.ZERO, COLOR_RATE);
    }

    function testDiceUnderSeven() public {
        _checkRound(G.GameType.DICE, G.BetChoice.UNDER_SEVEN, UNDER_SEVEN_SEED, G.BetChoice.UNDER_SEVEN, DICE_RATE);
    }

    function testDiceOverSeven() public {
        _checkRound(G.GameType.DICE, G.BetChoice.OVER_SEVEN, OVER_SEVEN_SEED, G.BetChoice.OVER_SEVEN, DICE_RATE);
    }

    function testDiceExactSeven() public {
        _checkRound(
            G.GameType.DICE, G.BetChoice.EXACT_SEVEN, EXACT_SEVEN_SEED,
            G.BetChoice.EXACT_SEVEN, SEVEN_RATE
        );
    }

    function testDiceOverLosesOnSeven() public {
        _checkRound(G.GameType.DICE, G.BetChoice.OVER_SEVEN, EXACT_SEVEN_SEED, G.BetChoice.EXACT_SEVEN, DICE_RATE);
    }

    function testDiceSevenLosesToUnder() public {
        _checkRound(
            G.GameType.DICE, G.BetChoice.EXACT_SEVEN, UNDER_SEVEN_SEED,
            G.BetChoice.UNDER_SEVEN, SEVEN_RATE
        );
    }

    function testRejectAllMismatchedChoicesWithoutTakingMoney() public {
        uint id = _open(SECRET);
        _assertStatus(id, ChainLuck.BetStatus.NONE);

        vm.startPrank(PLAYER);
        casino.deposit{value: 1 ether}();
        for (uint game = 0; game < GAME_COUNT; game++) {
            for (uint choice = 0; choice < CHOICE_COUNT; choice++) {
                G.GameType allowed = choice < uint(G.BetChoice.RED)
                    ? G.GameType.COIN_FLIP
                    : choice < uint(G.BetChoice.UNDER_SEVEN) ? G.GameType.ROULETTE : G.GameType.DICE;
                if (G.GameType(game) == allowed) continue;
                vm.expectRevert(ChainLuck.InvalidChoice.selector);
                casino.placeBet(id, DEFAULT_SEED, G.GameType(game), G.BetChoice(choice), 10000);
            }
        }
        vm.stopPrank();

        assertEq(casino.reserved(), 0);
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE - 1 ether);
        assertEq(casino.chips(PLAYER), 10000);
        assertEq(casino.totalCredits(), 1 ether);
        _assertStatus(id, ChainLuck.BetStatus.NONE);
    }

    function testSelectionCannotChangeAfterBet() public {
        uint id = _open(SECRET);
        vm.startPrank(PLAYER);
        casino.deposit{value: 2 ether}();
        casino.placeBet(id, DEFAULT_SEED, G.GameType.ROULETTE, G.BetChoice.ZERO, 10000);

        vm.expectRevert(ChainLuck.AlreadyBet.selector);
        casino.placeBet(id, DEFAULT_SEED, G.GameType.DICE, G.BetChoice.EXACT_SEVEN, 10000);
        vm.expectRevert(ChainLuck.AlreadyBet.selector);
        casino.placeBet(id, DEFAULT_SEED, G.GameType.ROULETTE, G.BetChoice.RED, 10000);
        vm.stopPrank();

        _assertSelection(id, G.GameType.ROULETTE, G.BetChoice.ZERO);
        assertEq(casino.reserved(), 36 ether);
        assertEq(casino.chips(PLAYER), 10000);
    }

    function testZeroRequiresFullReserveIncludingExistingCredits() public {
        uint first = _open(SECRET);
        uint second = _open(SECOND_SECRET);

        vm.deal(address(casino), 35.95 ether - 1 wei);
        vm.prank(PLAYER);
        casino.deposit{value: 1 ether}();
        vm.prank(OTHER);
        casino.deposit{value: 1 ether}();
        vm.prank(PLAYER);
        casino.placeBet(first, TAILS_SEED, G.GameType.COIN_FLIP, G.BetChoice.TAILS, 10000);
        casino.reveal(first, SECRET);
        assertEq(casino.totalCredits(), 2.95 ether);

        vm.expectRevert(ChainLuck.BankTooSmall.selector);
        vm.prank(OTHER);
        casino.placeBet(second, DEFAULT_SEED, G.GameType.ROULETTE, G.BetChoice.ZERO, 10000);

        vm.deal(address(this), 1 wei);
        casino.fund{value: 1 wei}();
        vm.prank(OTHER);
        casino.placeBet(second, DEFAULT_SEED, G.GameType.ROULETTE, G.BetChoice.ZERO, 10000);

        assertEq(casino.reserved(), 36 ether);
        assertEq(address(casino).balance, casino.totalCredits() + casino.reserved());
    }

    function testMixedGamesRefundReleaseAndWithdrawal() public {
        uint zero = _open(SECRET);
        uint seven = _open(SECOND_SECRET);
        uint coin = _open(THIRD_SECRET);

        vm.startPrank(PLAYER);
        casino.deposit{value: 2 ether}();
        casino.placeBet(zero, ZERO_SEED, G.GameType.ROULETTE, G.BetChoice.ZERO, 10000);
        casino.placeBet(seven, DEFAULT_SEED, G.GameType.DICE, G.BetChoice.EXACT_SEVEN, 10000);
        vm.stopPrank();
        vm.prank(OTHER);
        casino.deposit{value: 1 ether}();
        vm.prank(OTHER);
        casino.placeBet(coin, DEFAULT_SEED, G.GameType.COIN_FLIP, G.BetChoice.HEADS, 10000);
        assertEq(casino.reserved(), 43.8 ether);

        casino.reveal(seven, SECOND_SECRET);
        assertEq(casino.credits(PLAYER), 5.85 ether);
        assertEq(casino.reserved(), 37.95 ether);

        casino.reveal(coin, THIRD_SECRET);
        assertEq(casino.credits(OTHER), 0);
        assertEq(casino.reserved(), 36 ether);

        vm.warp(block.timestamp + REVEAL_WINDOW + 1);
        vm.prank(PLAYER);
        casino.refund(zero);
        assertEq(casino.reserved(), 0);
        assertEq(casino.totalCredits(), 6.85 ether);
        assertEq(casino.chips(PLAYER), 68500);
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE - 2 ether);
        _assertStatus(zero, ChainLuck.BetStatus.REFUNDED);
        _assertSelection(zero, G.GameType.ROULETTE, G.BetChoice.ZERO);

        vm.prank(PLAYER);
        casino.withdraw(68500);
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE + 4.85 ether);
        assertEq(casino.totalCredits(), 0);
    }

    function testFuzzRefundEveryChoice(uint rawChoice, uint rawAmount) public {
        uint choice = rawChoice % CHOICE_COUNT;
        uint stake = bound(rawAmount, MIN_BET_CHIPS, 2000);
        uint amount = stake * CHIP_VALUE;
        G.GameType game = choice < uint(G.BetChoice.RED)
            ? G.GameType.COIN_FLIP
            : choice < uint(G.BetChoice.UNDER_SEVEN) ? G.GameType.ROULETTE : G.GameType.DICE;
        uint id = _open(SECRET);
        vm.startPrank(PLAYER);
        casino.deposit{value: amount}();
        casino.placeBet(id, DEFAULT_SEED, game, G.BetChoice(choice), stake);
        vm.stopPrank();

        uint[8] memory rates = [
                    COIN_RATE, COIN_RATE, COLOR_RATE, COLOR_RATE,
                    ZERO_RATE, DICE_RATE, DICE_RATE, SEVEN_RATE
            ];

        assertEq(casino.reserved(), stake * rates[choice] / SCALE * CHIP_VALUE);

        vm.warp(block.timestamp + REVEAL_WINDOW + 1);
        vm.prank(PLAYER);
        casino.refund(id);
        assertEq(casino.chips(PLAYER), stake);
        assertEq(casino.totalCredits(), amount);
        vm.prank(PLAYER);
        casino.withdraw(stake);
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE);
        assertEq(casino.reserved(), 0);
        assertEq(casino.totalCredits(), 0);
        assertEq(address(casino).balance, INITIAL_BANK);
    }

    function _open(bytes32 secret) private returns (uint) {
        return casino.openRound(keccak256(abi.encode(secret)));
    }

    function _checkRound(
        G.GameType game,
        G.BetChoice choice,
        bytes32 seed,
        G.BetChoice outcome,
        uint rate
    ) private {
        uint id = _open(SECRET);
        vm.prank(PLAYER);
        casino.deposit{value: 1 ether}();
        vm.expectEmit(true, true, false, true, address(casino));
        emit BetPlaced(id, PLAYER, 1 ether, seed, block.timestamp + REVEAL_WINDOW, game, choice);
        vm.prank(PLAYER);
        casino.placeBet(id, seed, game, choice, 10000);
        _assertSelection(id, game, choice);

        uint maxPayout = rate * 1 ether / SCALE;
        assertEq(casino.reserved(), maxPayout);
        uint payout = outcome == choice ? maxPayout : 0;
        vm.expectEmit(true, true, false, true, address(casino));
        emit RoundSettled(id, PLAYER, SECRET, payout, game, outcome);
        casino.reveal(id, SECRET);

        _assertStatus(id, ChainLuck.BetStatus.SETTLED);
        assertEq(casino.reserved(), 0);
        assertEq(casino.credits(PLAYER), payout);
        assertEq(casino.totalCredits(), payout);

        if (payout != 0) {
            vm.prank(PLAYER);
            casino.withdraw(payout / CHIP_VALUE);
        }

        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE - 1 ether + payout);
        assertEq(address(casino).balance, INITIAL_BANK + 1 ether - payout);
        assertEq(casino.totalCredits(), 0);
    }

    function _assertStatus(uint id, ChainLuck.BetStatus expected) private view {
        (,,,, ChainLuck.BetStatus status,,) = casino.bets(id);
        assertEq(uint8(status), uint8(expected));
    }

    function _assertSelection(uint id, G.GameType game, G.BetChoice choice) private view {
        (,,,,, G.GameType savedGame, G.BetChoice savedChoice) = casino.bets(id);
        assertTrue(savedGame == game);
        assertTrue(savedChoice == choice);
    }
}