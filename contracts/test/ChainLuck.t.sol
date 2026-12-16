// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.10;

import {Test} from "forge-std/Test.sol";
import {ChainLuck} from "../src/ChainLuck.sol";

contract ChainLuckTest is Test {
    ChainLuck game = new ChainLuck();
    bytes32 constant COMMITMENT = 0x290decd9548b62a8d60345a988386fc84ba6bc95484008f6362f93160ef3e563;

    bytes32 constant SEED = bytes32(uint(42));
    address constant PLAYER = address(123);
    address constant OTHER = address(456);

    event RoundOpened(uint indexed roundId, bytes32 commitment);
    event Funded(address indexed sender, uint amount);
    event BetPlaced(
        uint indexed roundId, address indexed player, uint amount, bytes32 playerSeed, uint deadline
    );

    function setUp() public {
        vm.deal(address(this), 20 ether);
        vm.deal(PLAYER, 10 ether);
        vm.deal(OTHER, 10 ether);
    }

    function testConstructorSetsCroupier() public view {
        assertEq(game.croupier(), address(this));
        assertEq(game.roundCount(), 0);
    }

    function testAcceptsMatchingSecret() public view {
        assertTrue(game.verifySecret(bytes32(0), COMMITMENT));
    }

    function testRejectsWrongSecret() public view {
        assertFalse(game.verifySecret(bytes32(uint(1)), COMMITMENT));
    }

    function testOpensFirstRound() public {
        uint roundId = game.openRound(COMMITMENT);
        assertEq(roundId, 1);
        assertEq(game.commitments(roundId), COMMITMENT);
    }

    function testSecondRoundPreservesFirst() public {
        bytes32 secondSecret = bytes32(uint(1));
        bytes32 secondCommitment = keccak256(abi.encodePacked(secondSecret));

        uint firstId = game.openRound(COMMITMENT);
        uint secondId = game.openRound(secondCommitment);

        assertEq(firstId, 1);
        assertEq(secondId, 2);
        assertEq(game.commitments(firstId), COMMITMENT);
        assertEq(game.commitments(secondId), secondCommitment);
    }

    function testOnlyCroupierCanOpenRound() public {
        vm.expectRevert(ChainLuck.OnlyCroupier.selector);
        vm.prank(PLAYER);
        game.openRound(COMMITMENT);

        assertEq(game.roundCount(), 0);
        assertEq(game.openRound(COMMITMENT), 1);
    }

    function testOpenRejectsEmptyCommitment() public {
        vm.expectRevert(ChainLuck.EmptyCommitment.selector);
        game.openRound(bytes32(0));

        assertEq(game.roundCount(), 0);
    }

    function testOpenRejectsReusedCommitment() public {
        game.openRound(COMMITMENT);
        bytes32 second = keccak256(abi.encodePacked(SEED));
        game.openRound(second);

        vm.expectRevert(ChainLuck.ReusedCommitment.selector);
        game.openRound(COMMITMENT);

        assertEq(game.roundCount(), 2);
        assertEq(game.commitments(1), COMMITMENT);
        assertEq(game.commitments(2), second);
    }

    function testOpenEmitsRoundOpened() public {
        vm.expectEmit(true, false, false, true, address(game));
        emit RoundOpened(1, COMMITMENT);
        game.openRound(COMMITMENT);
    }

    function testFundAddsBankrollAndEmitsEvent() public {
        vm.expectEmit(true, false, false, true, address(game));
        emit Funded(PLAYER, 3 ether);
        vm.prank(PLAYER);
        game.fund{value: 3 ether}();

        assertEq(address(game).balance, 3 ether);
        assertEq(PLAYER.balance, 7 ether);
        assertEq(game.reserved(), 0);
        assertEq(game.credits(PLAYER), 0);
        assertEq(game.totalCredits(), 0);
    }

    function testFundRejectsZeroValue() public {
        vm.expectRevert(ChainLuck.ZeroValue.selector);
        game.fund();
    }

    function testBetStoresAllFieldsAndReservesPayout() public {
        game.fund{value: 4 ether}();
        uint id = game.openRound(COMMITMENT);

        vm.warp(1000);
        vm.prank(PLAYER);
        game.placeBet{value: 2 ether}(id, SEED);

        (address player, uint amount, bytes32 seed, uint deadline, ChainLuck.BetStatus status) = game.bets(id);

        assertEq(player, PLAYER);
        assertEq(amount, 2 ether);
        assertEq(seed, SEED);
        assertEq(deadline, 1300);
        assertEq(uint8(status), uint8(ChainLuck.BetStatus.ACTIVE));
        assertEq(PLAYER.balance, 8 ether);
        assertEq(address(game).balance, 6 ether);
        assertEq(game.reserved(), 4 ether);
        assertEq(game.totalCredits(), 0);
    }

    function testBetEmitsBetPlaced() public {
        game.fund{value: 1 ether}();
        uint id = game.openRound(COMMITMENT);

        vm.expectEmit(true, true, false, true, address(game));
        emit BetPlaced(id, PLAYER, 1 ether, SEED, block.timestamp + 5 minutes);
        vm.prank(PLAYER);
        game.placeBet{value: 1 ether}(id, SEED);
    }

    function testBetRejectsZeroAndUnknownIds() public {
        game.fund{value: 2 ether}();
        game.openRound(COMMITMENT);

        vm.startPrank(PLAYER);
        vm.expectRevert(ChainLuck.UnknownRound.selector);
        game.placeBet{value: 1 ether}(0, SEED);
        vm.expectRevert(ChainLuck.UnknownRound.selector);
        game.placeBet{value: 1 ether}(2, SEED);
        vm.stopPrank();

        assertEq(PLAYER.balance, 10 ether);
        assertEq(address(game).balance, 2 ether);
        assertEq(game.reserved(), 0);
    }

    function testBetRejectsZeroValue() public {
        uint id = game.openRound(COMMITMENT);

        vm.expectRevert(ChainLuck.ZeroValue.selector);
        vm.prank(PLAYER);
        game.placeBet(id, SEED);

        (,,,, ChainLuck.BetStatus status) = game.bets(id);
        assertEq(uint8(status), uint8(ChainLuck.BetStatus.NONE));
    }

    function testBetRejectsSecondPlayerAndPreservesFirstBet() public {
        game.fund{value: 5 ether}();
        uint id = game.openRound(COMMITMENT);
        vm.prank(PLAYER);
        game.placeBet{value: 1 ether}(id, SEED);

        vm.expectRevert(ChainLuck.AlreadyBet.selector);
        vm.prank(OTHER);
        game.placeBet{value: 2 ether}(id, bytes32(0));

        (address player, uint amount, bytes32 seed,,) = game.bets(id);
        assertEq(player, PLAYER);
        assertEq(amount, 1 ether);
        assertEq(seed, SEED);
        assertEq(OTHER.balance, 10 ether);
        assertEq(game.reserved(), 2 ether);
    }

    function testBetReservesFundsAcrossRounds() public {
        game.fund{value: 10 ether}();
        uint first = game.openRound(COMMITMENT);
        uint second = game.openRound(keccak256(abi.encodePacked(SEED)));
        uint third = game.openRound(keccak256(abi.encodePacked(bytes32(uint(43)))));

        vm.prank(PLAYER);
        game.placeBet{value: 4 ether}(first, SEED);
        vm.prank(OTHER);
        game.placeBet{value: 5 ether}(second, SEED);

        assertEq(address(game).balance, 19 ether);
        assertEq(game.reserved(), 18 ether);

        vm.expectRevert(ChainLuck.BankTooSmall.selector);
        vm.prank(PLAYER);
        game.placeBet{value: 2 ether}(third, SEED);

        assertEq(address(game).balance, 19 ether);
        assertEq(game.reserved(), 18 ether);
        assertEq(PLAYER.balance, 6 ether);

        vm.prank(PLAYER);
        game.placeBet{value: 1 ether}(third, SEED);
        assertEq(address(game).balance, 20 ether);
        assertEq(game.reserved(), 20 ether);
    }

    function testFuzzBankBoundary(uint96 rawAmount) public {
        uint amount = bound(uint(rawAmount), 1, 10 ether);
        uint id = game.openRound(COMMITMENT);

        vm.deal(address(game), amount - 1);
        vm.expectRevert(ChainLuck.BankTooSmall.selector);
        vm.prank(PLAYER);
        game.placeBet{value: amount}(id, SEED);
        assertEq(game.reserved(), 0);
        assertEq(PLAYER.balance, 10 ether);

        game.fund{value: 1 wei}();
        vm.prank(PLAYER);
        game.placeBet{value: amount}(id, SEED);

        assertEq(game.reserved(), 2 * amount);
        assertEq(address(game).balance, 2 * amount);
    }
}
