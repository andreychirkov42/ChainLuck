pragma solidity ^0.8.10;

import {Test} from "forge-std/Test.sol";
import {ChainLuck} from "../src/ChainLuck.sol";
import {GameLogic as G} from "../src/GameLogic.sol";

contract ChainLuckPaymentsTest is Test {
    ChainLuck private game;

    address private constant PLAYER = address(123);
    address private constant OTHER = address(456);
    bytes32 private constant SECRET = bytes32(0);
    bytes32 private constant SECOND_SECRET = bytes32(uint(1));
    bytes32 private constant THIRD_SECRET = bytes32(uint(2));
    bytes32 private constant WIN_SEED = bytes32(uint(4));
    bytes32 private constant SECOND_WIN_SEED = bytes32(uint(2));

    uint private constant CHIP_VALUE = 0.0001 ether;
    uint private constant MIN_BET_CHIPS = 20;
    uint private constant INITIAL_BANK = 10 ether;
    uint private constant INITIAL_PLAYER_BALANCE = 5 ether;
    uint private constant CROUPIER_BALANCE = 10 ether;

    bool private rejectPayment;
    uint private creditAtReceipt;

    event BetRefunded(uint indexed roundId, address indexed player, uint amount);
    event Withdrawn(address indexed player, uint amount);

    function setUp() public {
        game = new ChainLuck();
        vm.deal(address(this), INITIAL_BANK + CROUPIER_BALANCE);
        game.fund{value: INITIAL_BANK}();
        vm.deal(PLAYER, INITIAL_PLAYER_BALANCE);
        vm.deal(OTHER, INITIAL_PLAYER_BALANCE);
    }

    receive() external payable {
        if (rejectPayment) revert();
        creditAtReceipt = game.credits(address(this));
    }

    function testRefundOnlyAfterDeadline() public {
        vm.prank(PLAYER);
        game.deposit{value: 0.9 ether}();
        uint id = _place(PLAYER, SECRET, WIN_SEED, 0.1 ether);
        assertEq(game.chips(PLAYER), 9000);
        assertEq(game.reserved(), 0.195 ether);
        (,,, uint deadline,,,) = game.bets(id);

        vm.startPrank(PLAYER);
        vm.expectRevert(ChainLuck.RevealStillOpen.selector);
        game.refund(id);
        vm.warp(deadline);
        vm.expectRevert(ChainLuck.RevealStillOpen.selector);
        game.refund(id);

        vm.warp(deadline + 1);
        vm.expectEmit(true, true, false, true, address(game));
        emit BetRefunded(id, PLAYER, 0.1 ether);
        game.refund(id);
        vm.stopPrank();

        _assertStatus(id, ChainLuck.BetStatus.REFUNDED);
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE - 1 ether);
        assertEq(address(game).balance, INITIAL_BANK + 1 ether);
        assertEq(game.reserved(), 0);
        assertEq(game.chips(PLAYER), 10000);
        assertEq(game.totalCredits(), 1 ether);
    }

    function testOnlyBettorCanRefund() public {
        uint id = _place(PLAYER, SECRET, WIN_SEED, 1 ether);
        _expire(id);

        vm.expectRevert(ChainLuck.OnlyPlayer.selector);
        vm.prank(OTHER);
        game.refund(id);

        _assertStatus(id, ChainLuck.BetStatus.ACTIVE);
        assertEq(game.reserved(), 1.95 ether);
        assertEq(OTHER.balance, INITIAL_PLAYER_BALANCE);
    }

    function testNoRefundWithoutActiveBet() public {
        uint id = game.openRound(keccak256(abi.encode(SECRET)));
        vm.startPrank(PLAYER);
        vm.expectRevert(ChainLuck.BetNotActive.selector);
        game.refund(0);
        vm.expectRevert(ChainLuck.BetNotActive.selector);
        game.refund(id);
        vm.stopPrank();
    }

    function testFuzzRefundBlocksSecondRefundAndReveal(uint rawChips) public {
        uint stake = bound(rawChips, MIN_BET_CHIPS, INITIAL_PLAYER_BALANCE / CHIP_VALUE);
        uint amount = stake * CHIP_VALUE;
        uint id = _place(PLAYER, SECRET, WIN_SEED, amount);
        _expire(id);
        vm.startPrank(PLAYER);
        game.refund(id);
        vm.expectRevert(ChainLuck.BetNotActive.selector);
        game.refund(id);
        vm.stopPrank();

        vm.expectRevert(ChainLuck.BetNotActive.selector);
        game.reveal(id, SECRET);
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE - amount);
        assertEq(game.chips(PLAYER), stake);
        assertEq(game.credits(PLAYER), amount);
        assertEq(game.totalCredits(), amount);
        assertEq(game.reserved(), 0);

        vm.prank(PLAYER);
        game.withdraw(stake);
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE);
        assertEq(game.totalCredits(), 0);
        assertEq(address(game).balance, INITIAL_BANK);
    }

    function testCannotRefundSettledBet() public {
        uint id = _place(PLAYER, SECRET, WIN_SEED, 1 ether);
        game.reveal(id, SECRET);
        _expire(id);

        vm.expectRevert(ChainLuck.BetNotActive.selector);
        vm.prank(PLAYER);
        game.refund(id);
        assertEq(game.credits(PLAYER), 1.95 ether);
    }

    function testRefundAndWithdrawalLeaveOtherReserveIntact() public {
        uint first = _place(PLAYER, SECRET, WIN_SEED, 1 ether);
        uint second = _place(PLAYER, SECOND_SECRET, WIN_SEED, 2 ether);
        game.reveal(first, SECRET);

        _expire(second);
        uint third = _place(OTHER, THIRD_SECRET, WIN_SEED, 3 ether);

        vm.startPrank(PLAYER);
        game.refund(second);
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE - 3 ether);
        assertEq(game.credits(PLAYER), 3.95 ether);
        assertEq(game.totalCredits(), 3.95 ether);
        assertEq(game.reserved(), 5.85 ether);

        game.withdraw(39500);
        vm.stopPrank();
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE + 0.95 ether);
        assertEq(game.totalCredits(), 0);
        assertEq(game.reserved(), 5.85 ether);
        _assertStatus(third, ChainLuck.BetStatus.ACTIVE);
    }

    function testPartialWithdrawalPaysOnlyRequestedChips() public {
        vm.prank(PLAYER);
        game.deposit{value: 1 ether}();
        vm.prank(OTHER);
        game.deposit{value: 2 ether}();

        vm.expectEmit(true, false, false, true, address(game));
        emit Withdrawn(PLAYER, 0.25 ether);
        vm.prank(PLAYER);
        game.withdraw(2500);

        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE - 0.75 ether);
        assertEq(game.chips(PLAYER), 7500);
        assertEq(game.chips(OTHER), 20000);
        assertEq(game.totalCredits(), 2.75 ether);
        assertEq(address(game).balance, INITIAL_BANK + 2.75 ether);
    }

    function testWithdrawRejectsZeroAndExcessChips() public {
        vm.startPrank(PLAYER);
        game.deposit{value: 1 ether}();
        vm.expectRevert(ChainLuck.ZeroValue.selector);
        game.withdraw(0);
        vm.expectRevert(ChainLuck.InsufficientBalance.selector);
        game.withdraw(10001);
        vm.stopPrank();

        assertEq(game.chips(PLAYER), 10000);
        assertEq(game.totalCredits(), 1 ether);
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE - 1 ether);
    }

    function testWithdrawPaysOnlyCallerAndOnlyOnce() public {
        uint first = _place(PLAYER, SECRET, WIN_SEED, 1 ether);
        uint second = _place(OTHER, SECOND_SECRET, SECOND_WIN_SEED, 2 ether);
        game.reveal(first, SECRET);
        game.reveal(second, SECOND_SECRET);

        assertEq(game.totalCredits(), 5.85 ether);
        vm.expectEmit(true, false, false, true, address(game));
        emit Withdrawn(PLAYER, 1.95 ether);
        vm.prank(PLAYER);
        game.withdraw(19500);

        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE + 0.95 ether);
        assertEq(game.credits(PLAYER), 0);
        assertEq(game.credits(OTHER), 3.9 ether);
        assertEq(game.totalCredits(), 3.9 ether);

        vm.expectRevert(ChainLuck.InsufficientBalance.selector);
        vm.prank(PLAYER);
        game.withdraw(1);

        vm.prank(OTHER);
        game.withdraw(39000);
        assertEq(OTHER.balance, INITIAL_PLAYER_BALANCE + 1.9 ether);
        assertEq(game.totalCredits(), 0);
    }

    function testWithdrawAccumulatesSeveralWins() public {
        uint first = _place(PLAYER, SECRET, WIN_SEED, 1 ether);
        uint second = _place(PLAYER, SECOND_SECRET, SECOND_WIN_SEED, 2 ether);
        game.reveal(first, SECRET);
        game.reveal(second, SECOND_SECRET);
        assertEq(game.credits(PLAYER), 5.85 ether);

        vm.prank(PLAYER);
        game.withdraw(58500);
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE + 2.85 ether);
        assertEq(game.credits(PLAYER), 0);
        assertEq(game.totalCredits(), 0);
    }

    function testRefundCreditsChipsEvenWhenReceiverRejectsEther() public {
        uint id = _place(address(this), SECRET, WIN_SEED, 1 ether);
        _expire(id);
        rejectPayment = true;
        game.refund(id);
        _assertStatus(id, ChainLuck.BetStatus.REFUNDED);
        assertEq(game.reserved(), 0);
        assertEq(game.chips(address(this)), 10000);
        assertEq(address(this).balance, CROUPIER_BALANCE - 1 ether);

        vm.expectRevert(ChainLuck.TransferFailed.selector);
        game.withdraw(10000);
        assertEq(game.credits(address(this)), 1 ether);
        assertEq(game.totalCredits(), 1 ether);

        rejectPayment = false;
        game.withdraw(10000);
        assertEq(address(this).balance, CROUPIER_BALANCE);
        assertEq(game.totalCredits(), 0);
    }

    function testWithdrawTransferFailureAllowsRetry() public {
        uint id = _place(address(this), SECRET, WIN_SEED, 1 ether);
        game.reveal(id, SECRET);

        rejectPayment = true;
        vm.expectRevert(ChainLuck.TransferFailed.selector);
        game.withdraw(19500);
        vm.expectRevert(ChainLuck.TransferFailed.selector);
        game.withdraw(4000);
        assertEq(game.credits(address(this)), 1.95 ether);
        assertEq(game.totalCredits(), 1.95 ether);
        assertEq(address(this).balance, CROUPIER_BALANCE - 1 ether);

        rejectPayment = false;
        game.withdraw(4000);
        assertEq(creditAtReceipt, 1.55 ether);
        assertEq(game.chips(address(this)), 15500);
        assertEq(game.totalCredits(), 1.55 ether);
        assertEq(address(this).balance, CROUPIER_BALANCE - 0.6 ether);

        game.withdraw(15500);
        assertEq(creditAtReceipt, 0);
        assertEq(address(this).balance, CROUPIER_BALANCE + 0.95 ether);
        assertEq(game.totalCredits(), 0);
    }

    function _place(address player, bytes32 secret, bytes32 seed, uint amount) private returns (uint id) {
        id = game.openRound(keccak256(abi.encode(secret)));
        vm.startPrank(player);
        game.deposit{value: amount}();
        game.placeBet(id, seed, G.GameType.COIN_FLIP, G.BetChoice.HEADS, amount / CHIP_VALUE);
        vm.stopPrank();
    }

    function _expire(uint id) private {
        (,,, uint deadline,,,) = game.bets(id);
        vm.warp(deadline + 1);
    }

    function _assertStatus(uint id, ChainLuck.BetStatus expected) private view {
        (,,,, ChainLuck.BetStatus status,,) = game.bets(id);
        assertEq(uint8(status), uint8(expected));
    }
}
