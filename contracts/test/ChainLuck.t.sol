pragma solidity ^0.8.10;

import {Test} from "forge-std/Test.sol";
import {ChainLuck} from "../src/ChainLuck.sol";
import {GameLogic as G} from "../src/GameLogic.sol";

contract ChainLuckTest is Test {
    ChainLuck private game = new ChainLuck();

    address private constant PLAYER = address(123);
    address private constant OTHER = address(456);
    bytes32 private constant SECRET = bytes32(0);
    bytes32 private constant SECOND_SECRET = bytes32(uint(1));
    bytes32 private constant THIRD_SECRET = bytes32(uint(43));
    bytes32 private constant SEED = bytes32(uint(42));
    bytes32 private constant OTHER_SEED = bytes32(0);
    bytes32 private constant COMMITMENT = 0x290decd9548b62a8d60345a988386fc84ba6bc95484008f6362f93160ef3e563;

    uint private constant CHIP_VALUE = 0.0001 ether;
    uint private constant MIN_BET_CHIPS = 20;
    uint private constant SCALE = 100;
    uint private constant COIN_RATE = 195;
    uint private constant REVEAL_WINDOW = 5 minutes;
    uint private constant BET_TIME = 1000;
    uint private constant INITIAL_PLAYER_BALANCE = 10 ether;
    uint private constant INITIAL_CROUPIER_BALANCE = 20 ether;

    event RoundOpened(uint indexed roundId, bytes32 commitment);
    event Funded(address indexed sender, uint amount);
    event BetPlaced(
        uint indexed roundId,
        address indexed player,
        uint amount,
        bytes32 playerSeed,
        uint deadline,
        G.GameType game,
        G.BetChoice choice
    );

    function setUp() public {
        vm.deal(address(this), INITIAL_CROUPIER_BALANCE);
        vm.deal(PLAYER, INITIAL_PLAYER_BALANCE);
        vm.deal(OTHER, INITIAL_PLAYER_BALANCE);
    }

    function testConstructorSetsCroupier() public view {
        assertEq(game.croupier(), address(this));
        assertEq(game.roundCount(), 0);
    }

    function testAcceptsMatchingSecret() public view {
        assertTrue(game.verifySecret(SECRET, COMMITMENT));
    }

    function testRejectsWrongSecret() public view {
        assertFalse(game.verifySecret(SECOND_SECRET, COMMITMENT));
    }

    function testOpensFirstRound() public {
        uint roundId = game.openRound(COMMITMENT);
        assertEq(roundId, 1);
        assertEq(game.commitments(roundId), COMMITMENT);
    }

    function testSecondRoundPreservesFirst() public {
        bytes32 secondCommitment = keccak256(abi.encodePacked(SECOND_SECRET));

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

        bytes32 second = keccak256(abi.encodePacked(SEED));
        vm.expectEmit(true, false, false, true, address(game));
        emit RoundOpened(2, second);
        game.openRound(second);
    }

    function testFundAddsBankrollAndEmitsEvent() public {
        vm.expectEmit(true, false, false, true, address(game));
        emit Funded(address(this), 3 ether);
        game.fund{value: 3 ether}();

        assertEq(address(game).balance, 3 ether);
        assertEq(address(this).balance, INITIAL_CROUPIER_BALANCE - 3 ether);
        assertEq(game.reserved(), 0);
        assertEq(game.credits(address(this)), 0);
        assertEq(game.totalCredits(), 0);
    }

    function testFundRejectsZeroValue() public {
        vm.expectRevert(ChainLuck.ZeroValue.selector);
        game.fund();
    }

    function testOnlyCroupierCanFundBank() public {
        vm.expectRevert(ChainLuck.OnlyCroupier.selector);
        vm.prank(PLAYER);
        game.fund{value: 1 ether}();
        assertEq(address(game).balance, 0);
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE);
    }

    function testBetStoresAllFieldsAndReservesPayout() public {
        game.fund{value: 4 ether}();
        uint id = game.openRound(COMMITMENT);
        vm.prank(PLAYER);
        game.deposit{value: 3 ether}();

        vm.warp(BET_TIME);
        vm.prank(PLAYER);
        game.placeBet(id, SEED, G.GameType.ROULETTE, G.BetChoice.BLACK, 20000);

        (
            address player,
            uint amount,
            bytes32 seed,
            uint deadline,
            ChainLuck.BetStatus status,
            G.GameType selectedGame,
            G.BetChoice choice
        ) = game.bets(id);
        assertTrue(selectedGame == G.GameType.ROULETTE);
        assertTrue(choice == G.BetChoice.BLACK);
        assertEq(player, PLAYER);
        assertEq(amount, 2 ether);
        assertEq(seed, SEED);
        assertEq(deadline, BET_TIME + REVEAL_WINDOW);
        assertEq(uint8(status), uint8(ChainLuck.BetStatus.ACTIVE));
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE - 3 ether);
        assertEq(address(game).balance, 7 ether);
        assertEq(game.reserved(), 4 ether);
        assertEq(game.chips(PLAYER), 10000);
        assertEq(game.totalCredits(), 1 ether);
    }

    function testBetEmitsBetPlaced() public {
        game.fund{value: 1 ether}();
        uint id = game.openRound(COMMITMENT);
        vm.prank(PLAYER);
        game.deposit{value: 1 ether}();

        vm.expectEmit(true, true, false, true, address(game));
        emit BetPlaced(id, PLAYER, 1 ether, SEED, block.timestamp + REVEAL_WINDOW, G.GameType.COIN_FLIP, G.BetChoice.HEADS);
        vm.prank(PLAYER);
        game.placeBet(id, SEED, G.GameType.COIN_FLIP, G.BetChoice.HEADS, 10000);
    }

    function testBetRejectsZeroAndUnknownIds() public {
        game.fund{value: 2 ether}();
        game.openRound(COMMITMENT);
        vm.startPrank(PLAYER);
        game.deposit{value: 1 ether}();
        vm.expectRevert(ChainLuck.UnknownRound.selector);
        game.placeBet(0, SEED, G.GameType.COIN_FLIP, G.BetChoice.HEADS, 10000);
        vm.expectRevert(ChainLuck.UnknownRound.selector);
        game.placeBet(2, SEED, G.GameType.COIN_FLIP, G.BetChoice.HEADS, 10000);
        vm.stopPrank();

        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE - 1 ether);
        assertEq(address(game).balance, 3 ether);
        assertEq(game.chips(PLAYER), 10000);
        assertEq(game.reserved(), 0);
    }

    function testBetRejectsZeroValue() public {
        uint id = game.openRound(COMMITMENT);
        vm.expectRevert(ChainLuck.ZeroValue.selector);
        vm.prank(PLAYER);
        game.placeBet(id, SEED, G.GameType.COIN_FLIP, G.BetChoice.HEADS, 0);

        (,,,, ChainLuck.BetStatus status,,) = game.bets(id);
        assertEq(uint8(status), uint8(ChainLuck.BetStatus.NONE));
    }

    function testBetRejectsSecondPlayerAndPreservesFirstBet() public {
        game.fund{value: 5 ether}();
        uint id = game.openRound(COMMITMENT);
        vm.startPrank(PLAYER);
        game.deposit{value: 1 ether}();
        game.placeBet(id, SEED, G.GameType.COIN_FLIP, G.BetChoice.HEADS, 10000);
        vm.stopPrank();

        vm.startPrank(OTHER);
        game.deposit{value: 2 ether}();
        vm.expectRevert(ChainLuck.AlreadyBet.selector);
        game.placeBet(id, OTHER_SEED, G.GameType.DICE, G.BetChoice.OVER_SEVEN, 20000);
        vm.stopPrank();

        (address player, uint amount, bytes32 seed,,,,) = game.bets(id);
        assertEq(player, PLAYER);
        assertEq(amount, 1 ether);
        assertEq(seed, SEED);
        assertEq(game.chips(OTHER), 20000);
        assertEq(game.totalCredits(), 2 ether);
        assertEq(game.reserved(), 1.95 ether);
    }

    function testBetReservesFundsAcrossRounds() public {
        game.fund{value: 11.4 ether}();

        uint first = game.openRound(COMMITMENT);
        uint second = game.openRound(keccak256(abi.encodePacked(SEED)));
        uint third = game.openRound(keccak256(abi.encodePacked(THIRD_SECRET)));

        vm.startPrank(PLAYER);
        game.deposit{value: 6 ether}();
        game.placeBet(first, SEED, G.GameType.DICE, G.BetChoice.UNDER_SEVEN, 40000);
        vm.stopPrank();

        vm.startPrank(OTHER);
        game.deposit{value: 5 ether}();
        game.placeBet(second, SEED, G.GameType.ROULETTE, G.BetChoice.RED, 50000);
        vm.stopPrank();

        assertEq(address(game).balance, 22.4 ether);
        assertEq(game.reserved(), 19.4 ether);
        assertEq(game.totalCredits(), 2 ether);

        vm.expectRevert(ChainLuck.BankTooSmall.selector);
        vm.prank(PLAYER);
        game.placeBet(third, SEED, G.GameType.COIN_FLIP, G.BetChoice.TAILS, 20000);

        assertEq(address(game).balance, 22.4 ether);
        assertEq(game.reserved(), 19.4 ether);
        assertEq(game.chips(PLAYER), 20000);
        assertEq(PLAYER.balance, INITIAL_PLAYER_BALANCE - 6 ether);

        vm.prank(PLAYER);
        game.placeBet(third, SEED, G.GameType.COIN_FLIP, G.BetChoice.TAILS, 10000);

        assertEq(address(game).balance, 22.4 ether);
        assertEq(game.reserved(), 21.35 ether);
        assertEq(game.totalCredits(), 1 ether);
    }

    function testFuzzBankBoundary(uint rawChips) public {
        uint stake = bound(rawChips, MIN_BET_CHIPS, INITIAL_PLAYER_BALANCE / CHIP_VALUE);
        uint amount = stake * CHIP_VALUE;
        uint id = game.openRound(COMMITMENT);
        uint payout = stake * COIN_RATE / SCALE * CHIP_VALUE;

        game.fund{value: payout - amount - 1 wei}();
        vm.startPrank(PLAYER);
        game.deposit{value: amount}();
        vm.expectRevert(ChainLuck.BankTooSmall.selector);
        game.placeBet(id, SEED, G.GameType.COIN_FLIP, G.BetChoice.HEADS, stake);
        vm.stopPrank();
        assertEq(game.reserved(), 0);
        assertEq(game.chips(PLAYER), stake);
        assertEq(game.totalCredits(), amount);

        game.fund{value: 1 wei}();
        vm.prank(PLAYER);
        game.placeBet(id, SEED, G.GameType.COIN_FLIP, G.BetChoice.HEADS, stake);

        assertEq(game.reserved(), payout);
        assertEq(address(game).balance, payout);
        assertEq(game.totalCredits(), 0);
    }

    function testMinimumBet() public {
        game.fund{value: 1 ether}();
        uint id = game.openRound(COMMITMENT);

        vm.startPrank(PLAYER);
        game.deposit{value: MIN_BET_CHIPS * CHIP_VALUE}();

        vm.expectRevert(ChainLuck.BetTooSmall.selector);
        game.placeBet(
            id,
            SEED,
            G.GameType.COIN_FLIP,
            G.BetChoice.HEADS,
            MIN_BET_CHIPS - 1
        );

        assertEq(game.chips(PLAYER), MIN_BET_CHIPS);
        assertEq(game.reserved(), 0);

        game.placeBet(
            id,
            SEED,
            G.GameType.COIN_FLIP,
            G.BetChoice.HEADS,
            MIN_BET_CHIPS
        );

        vm.stopPrank();

        assertEq(game.reserved(), 39 * CHIP_VALUE);
    }
}
