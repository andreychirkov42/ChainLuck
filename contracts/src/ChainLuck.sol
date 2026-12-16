// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.10;

contract ChainLuck {
    enum BetStatus {
        NONE,
        ACTIVE,
        SETTLED,
        REFUNDED
    }

    struct Bet {
        address player;
        uint amount;
        bytes32 playerSeed;
        uint deadline;
        BetStatus status;
    }

    uint public constant REVEAL_WINDOW = 5 minutes;
    address public immutable croupier;
    uint public roundCount;
    uint public reserved;
    uint public totalCredits;

    mapping(uint => bytes32) public commitments;
    mapping(uint => Bet) public bets;
    mapping(address => uint) public credits;
    mapping(bytes32 => bool) private usedCommitments;

    error OnlyCroupier();
    error EmptyCommitment();
    error ReusedCommitment();
    error ZeroValue();
    error UnknownRound();
    error AlreadyBet();
    error BankTooSmall();

    event RoundOpened(uint indexed roundId, bytes32 commitment);
    event Funded(address indexed sender, uint amount);
    event BetPlaced(
        uint indexed roundId,
        address indexed player,
        uint amount,
        bytes32 playerSeed,
        uint deadline
    );

    constructor() {
        croupier = msg.sender;
    }

    function verifySecret(bytes32 _secret, bytes32 _commitment) public pure returns (bool) {
        return keccak256(abi.encodePacked(_secret)) == _commitment;
    }

    function openRound(bytes32 _commitment) external returns (uint) {
        if (msg.sender != croupier) revert OnlyCroupier();
        if (_commitment == bytes32(0)) revert EmptyCommitment();
        if (usedCommitments[_commitment]) revert ReusedCommitment();

        usedCommitments[_commitment] = true;
        roundCount++;
        commitments[roundCount] = _commitment;
        emit RoundOpened(roundCount, _commitment);
        return roundCount;
    }

    function fund() external payable {
        if (msg.value == 0) revert ZeroValue();
        emit Funded(msg.sender, msg.value);
    }

    function placeBet(uint _roundId, bytes32 _playerSeed) external payable {
        if (_roundId == 0 || _roundId > roundCount) revert UnknownRound();
        if (bets[_roundId].status != BetStatus.NONE) revert AlreadyBet();
        if (msg.value == 0) revert ZeroValue();

        uint payout = 2 * msg.value;
        if (address(this).balance < reserved + totalCredits + payout) revert BankTooSmall();

        reserved += payout;
        uint deadline = block.timestamp + REVEAL_WINDOW;
        bets[_roundId] = Bet({
            player: msg.sender,
            amount: msg.value,
            playerSeed: _playerSeed,
            deadline: deadline,
            status: BetStatus.ACTIVE
        });

        emit BetPlaced(
            _roundId,
            msg.sender,
            msg.value,
            _playerSeed,
            deadline
        );
    }
}
