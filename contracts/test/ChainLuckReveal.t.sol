pragma solidity ^0.8.10;

import {Test} from "forge-std/Test.sol";
import {ChainLuck} from "../src/ChainLuck.sol";
import {GameLogic as G} from "../src/GameLogic.sol";

contract ChainLuckRevealTest is Test {
    ChainLuck private game;

    address private constant PLAYER = address(123);
    bytes32 private constant SECRET = bytes32(0);
    bytes32 private constant SECOND_SECRET = bytes32(uint(1));
    bytes32 private constant THIRD_SECRET = bytes32(uint(2));
    bytes32 private constant WIN_SEED = bytes32(uint(4));
    bytes32 private constant LOSS_SEED = bytes32(0);

    uint private constant CHIP_VALUE = 0.0001 ether;
    uint private constant MIN_BET_CHIPS = 20;
    uint private constant SCALE = 100;
    uint private constant COIN_RATE = 195;
    uint private constant INITIAL_BANK = 3 ether;
    uint private constant INITIAL_PLAYER_BALANCE = 5 ether;

    event RoundSettled(
        uint indexed roundId,
        address indexed player,
        bytes32 secret,
        uint payout,
        G.GameType game,
        G.BetChoice result
    );

    function setUp() public {
        game = new ChainLuck();
        vm.deal(address(this), INITIAL_BANK);
        game.fund{value: INITIAL_BANK}();
        vm.deal(PLAYER, INITIAL_PLAYER_BALANCE);
    }

    function testWinAtDeadlineCreditsPlayerAndEmitsResult() public {
        uint id = _placeBet(SECRET, WIN_SEED, 1 ether);
        (,,, uint deadline,,,) = game.bets(id);
        vm.warp(deadline);

        vm.expectEmit(true, true, false, true, address(game));
        emit RoundSettled(id, PLAYER, SECRET, 1.95 ether, G.GameType.COIN_FLIP, G.BetChoice.HEADS);
        game.reveal(id, SECRET);

        _assertStatus(id, ChainLuck.BetStatus.SETTLED);
        assertEq(game.reserved(), 0);
        assertEq(game.credits(PLAYER), 1.95 ether);
        assertEq(game.totalCredits(), 1.95 ether);
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE - 1 ether);
        assertEq(address(game).balance, INITIAL_BANK + 1 ether);
    }

    function testOnlyCroupierCanReveal() public {
        uint id = _placeBet(SECRET, WIN_SEED, 1 ether);

        vm.expectRevert(ChainLuck.OnlyCroupier.selector);
        vm.prank(PLAYER);
        game.reveal(id, SECRET);
    }

    function testCannotRevealBeforeBet() public {
        uint id = game.openRound(keccak256(abi.encode(SECRET)));

        vm.expectRevert(ChainLuck.BetNotActive.selector);
        game.reveal(id, SECRET);
    }

    function testWrongSecretAllowsRetry() public {
        uint id = _placeBet(SECRET, WIN_SEED, 1 ether);
        vm.expectRevert(ChainLuck.WrongSecret.selector);
        game.reveal(id, SECOND_SECRET);

        _assertStatus(id, ChainLuck.BetStatus.ACTIVE);
        assertEq(game.reserved(), 1.95 ether);
        assertEq(game.totalCredits(), 0);

        game.reveal(id, SECRET);
        assertEq(game.credits(PLAYER), 1.95 ether);
    }

    function testRevealOneSecondLateLeavesReserveIntact() public {
        uint id = _placeBet(SECRET, WIN_SEED, 1 ether);
        (,,, uint deadline,,,) = game.bets(id);
        vm.warp(deadline + 1);

        vm.expectRevert(ChainLuck.RevealExpired.selector);
        game.reveal(id, SECRET);

        _assertStatus(id, ChainLuck.BetStatus.ACTIVE);
        assertEq(game.reserved(), 1.95 ether);
        assertEq(game.totalCredits(), 0);
    }

    function testCannotSettleTwice() public {
        uint id = _placeBet(SECRET, WIN_SEED, 1 ether);
        game.reveal(id, SECRET);

        vm.expectRevert(ChainLuck.BetNotActive.selector);
        game.reveal(id, SECRET);

        assertEq(game.credits(PLAYER), 1.95 ether);
        assertEq(game.totalCredits(), 1.95 ether);
        assertEq(game.reserved(), 0);
    }

    function testSettlingOneRoundPreservesOtherReserveAndProtectsCredits() public {
        uint first = _placeBet(SECRET, WIN_SEED, 1 ether);
        uint second = _placeBet(SECOND_SECRET, LOSS_SEED, 2 ether);

        assertEq(game.reserved(), 5.85 ether);

        game.reveal(first, SECRET);
        _assertStatus(second, ChainLuck.BetStatus.ACTIVE);
        assertEq(game.reserved(), 3.9 ether);
        assertEq(game.totalCredits(), 1.95 ether);

        uint third = game.openRound(keccak256(abi.encode(THIRD_SECRET)));
        vm.expectRevert(ChainLuck.BankTooSmall.selector);
        vm.prank(PLAYER);
        game.placeBet(third, WIN_SEED, G.GameType.COIN_FLIP, G.BetChoice.HEADS, 2000);

        game.reveal(second, SECOND_SECRET);
        assertEq(game.reserved(), 0);
        assertEq(game.credits(PLAYER), 1.95 ether);
        assertEq(game.totalCredits(), 1.95 ether);
    }

    function testFuzzRevealAccounting(uint rawChips, bytes32 secret, bytes32 seed) public {
        uint stake = bound(rawChips, MIN_BET_CHIPS, INITIAL_BANK / CHIP_VALUE);
        uint amount = stake * CHIP_VALUE;
        uint id = _placeBet(secret, seed, amount);

        uint expected = uint(keccak256(abi.encode(secret, seed))) % 2 == 0
            ? stake * COIN_RATE / SCALE * CHIP_VALUE
            : 0;

        game.reveal(id, secret);

        _assertStatus(id, ChainLuck.BetStatus.SETTLED);
        assertEq(game.reserved(), 0);
        assertEq(game.credits(PLAYER), expected);
        assertEq(game.totalCredits(), expected);
        assertEq(address(game).balance, INITIAL_BANK + amount);
    }

    function _placeBet(bytes32 secret, bytes32 seed, uint amount) private returns (uint id) {
        id = game.openRound(keccak256(abi.encode(secret)));
        vm.startPrank(PLAYER);
        game.deposit{value: amount}();
        game.placeBet(id, seed, G.GameType.COIN_FLIP, G.BetChoice.HEADS, amount / CHIP_VALUE);
        vm.stopPrank();
    }

    function _assertStatus(uint id, ChainLuck.BetStatus expected) private view {
        (,,,, ChainLuck.BetStatus status,,) = game.bets(id);
        assertEq(uint8(status), uint8(expected));
    }

    function testWinRoundsDownToWholeChips() public {
        uint id = _placeBet(SECRET, WIN_SEED, 21 * CHIP_VALUE);
        assertEq(game.reserved(), 40 * CHIP_VALUE);

        game.reveal(id, SECRET);

        assertEq(game.reserved(), 0);
        assertEq(game.credits(PLAYER), 40 * CHIP_VALUE);
        assertEq(game.totalCredits(), 40 * CHIP_VALUE);
        assertEq(game.chips(PLAYER), 40);
    }
}