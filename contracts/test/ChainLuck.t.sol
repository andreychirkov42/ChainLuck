// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.10;

import {Test} from "forge-std/Test.sol";
import {ChainLuck} from "../src/ChainLuck.sol";

contract ChainLuckTest is Test{
    ChainLuck game = new ChainLuck();
    bytes32 constant COMMITMENT = 0x290decd9548b62a8d60345a988386fc84ba6bc95484008f6362f93160ef3e563;

    function testAcceptsMatchingSecret() public view {
        assertTrue(game.verifySecret(bytes32(0), COMMITMENT));
    }

    function testRejectsWrongSecret() public view {
        assertFalse(game.verifySecret(bytes32(uint256(1)), COMMITMENT));
    }

    function testOpensFirstRound() public {
        uint roundId = game.openRound(COMMITMENT);
        assertEq(roundId, 1);
        assertEq(game.commitments(roundId), COMMITMENT);
    }

    function testSecondRoundPreservesFirst() public {
        bytes32 secondSecret = bytes32(uint(1));
        bytes32 secondCommitment = keccak256(abi.encodePacked(secondSecret));

        uint256 firstId = game.openRound(COMMITMENT);
        uint256 secondId = game.openRound(secondCommitment);

        assertEq(firstId, 1);
        assertEq(secondId, 2);
        assertEq(game.commitments(firstId), COMMITMENT);
        assertEq(game.commitments(secondId), secondCommitment);
    }

    function testOnlyCroupierCanOpenRound() public {
        address player = address(123);

        vm.expectRevert();
        vm.prank(player);
        game.openRound(COMMITMENT);
    }
}