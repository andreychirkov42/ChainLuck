// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

// Временный контракт для проверки сервиса-крупье в локальной сети.
contract MockCasino {
    uint256 public constant REVEAL_TIMEOUT = 20;

    enum Status { None, Placed, Settled, Refunded }

    struct Bet {
        address player;
        uint256 amount;
        bytes32 commitment;
        bytes32 clientSeed;
        uint256 placedBlock;
        Status status;
    }

    address public immutable croupier;
    bytes32[] public commitments;
    uint256 public nextCommitment;
    uint256 public betCount;
    mapping(uint256 => Bet) public bets;

    event Committed(uint256 fromIndex, uint256 count);
    event BetPlaced(uint256 indexed betId, address indexed player, uint256 amount, bytes32 commitment, bytes32 clientSeed);
    event BetSettled(uint256 indexed betId, bool won, uint256 payout);
    event BetRefunded(uint256 indexed betId);

    constructor() payable {
        croupier = msg.sender;
    }

    modifier onlyCroupier() {
        require(msg.sender == croupier, "not croupier");
        _;
    }

    function commit(bytes32[] calldata hashes) external onlyCroupier {
        emit Committed(commitments.length, hashes.length);
        for (uint256 i = 0; i < hashes.length; i++) {
            commitments.push(hashes[i]);
        }
    }

    function freeCommitments() external view returns (uint256) {
        return commitments.length - nextCommitment;
    }

    function placeBet(bytes32 clientSeed) external payable returns (uint256 betId) {
        require(msg.value > 0, "zero bet");
        require(nextCommitment < commitments.length, "no commitments");
        require(address(this).balance >= msg.value * 2, "bank too small");

        betId = ++betCount;
        bytes32 commitment = commitments[nextCommitment++];
        bets[betId] = Bet(msg.sender, msg.value, commitment, clientSeed, block.number, Status.Placed);
        emit BetPlaced(betId, msg.sender, msg.value, commitment, clientSeed);
    }

    function reveal(uint256 betId, bytes32 secret) external onlyCroupier {
        Bet storage bet = bets[betId];
        require(bet.status == Status.Placed, "not placed");
        require(keccak256(abi.encodePacked(secret)) == bet.commitment, "wrong secret");

        bet.status = Status.Settled;
        uint256 roll = uint256(keccak256(abi.encodePacked(secret, bet.clientSeed, betId)));
        bool won = roll % 2 == 0;
        uint256 payout = won ? (bet.amount * 2 * 98) / 100 : 0;
        emit BetSettled(betId, won, payout);
        if (payout > 0) {
            payable(bet.player).transfer(payout);
        }
    }

    function refund(uint256 betId) external {
        Bet storage bet = bets[betId];
        require(bet.status == Status.Placed, "not placed");
        require(block.number > bet.placedBlock + REVEAL_TIMEOUT, "too early");

        bet.status = Status.Refunded;
        emit BetRefunded(betId);
        payable(bet.player).transfer(bet.amount);
    }

    receive() external payable {}
}
