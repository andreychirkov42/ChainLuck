// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.10;

contract ChainLuck {

    address public immutable croupier;
    uint public roundCount;
    mapping(uint => bytes32) public commitments;

    constructor(){
        croupier = msg.sender;
    }


    function verifySecret(bytes32 secret, bytes32 commitment) public pure returns(bool){
        return keccak256(abi.encodePacked(secret)) == commitment;
    }

    function openRound(bytes32 _commitment) external returns (uint){
        require(msg.sender == croupier);
        roundCount++;
        commitments[roundCount] = _commitment;
        return roundCount;
    }
}
