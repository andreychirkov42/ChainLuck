pragma solidity ^0.8.10;

import {GameLogic} from "./GameLogic.sol";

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
        GameLogic.GameType game;
        GameLogic.BetChoice choice;
    }

    uint public constant REVEAL_WINDOW = 5 minutes;
    uint public constant CHIP_VALUE = GameLogic.CHIP_VALUE;
    uint public constant MIN_BET_CHIPS = 20;
    address public immutable croupier;
    uint public roundCount;
    uint public reserved;
    uint public totalCredits;

    mapping(uint => bytes32) public commitments;
    mapping(uint => Bet) public bets;
    mapping(address => uint) public credits;
    mapping(bytes32 => bool) private _usedCommitments;

    error OnlyCroupier();
    error EmptyCommitment();
    error ReusedCommitment();
    error ZeroValue();
    error UnknownRound();
    error AlreadyBet();
    error BankTooSmall();
    error InvalidDeposit();
    error InsufficientBalance();
    error BetNotActive();
    error RevealExpired();
    error WrongSecret();
    error OnlyPlayer();
    error RevealStillOpen();
    error TransferFailed();
    error InvalidChoice();
    error BetTooSmall();

    event RoundOpened(uint indexed roundId, bytes32 commitment);
    event Funded(address indexed sender, uint amount);
    event Deposited(address indexed player, uint amount);
    event BetPlaced(
        uint indexed roundId,
        address indexed player,
        uint amount,
        bytes32 playerSeed,
        uint deadline,
        GameLogic.GameType game,
        GameLogic.BetChoice choice
    );
    event RoundSettled(
        uint indexed roundId,
        address indexed player,
        bytes32 secret,
        uint payout,
        GameLogic.GameType game,
        GameLogic.BetChoice result
    );
    event BetRefunded(uint indexed roundId, address indexed player, uint amount);
    event Withdrawn(address indexed player, uint amount);

    modifier onlyCroupier() {
        if (msg.sender != croupier) revert OnlyCroupier();
        _;
    }

    constructor() {
        croupier = msg.sender;
    }

    function verifySecret(bytes32 _secret, bytes32 _commitment) public pure returns (bool) {
        return keccak256(abi.encodePacked(_secret)) == _commitment;
    }

    function openRound(bytes32 _commitment) external onlyCroupier returns (uint) {
        if (_commitment == bytes32(0)) revert EmptyCommitment();
        if (_usedCommitments[_commitment]) revert ReusedCommitment();

        _usedCommitments[_commitment] = true;
        uint roundId = ++roundCount;
        commitments[roundId] = _commitment;

        emit RoundOpened(roundId, _commitment);
        return roundId;
    }

    function fund() external payable onlyCroupier {
        if (msg.value == 0) revert ZeroValue();
        emit Funded(msg.sender, msg.value);
    }

    function placeBet(
        uint _roundId,
        bytes32 _playerSeed,
        GameLogic.GameType _game,
        GameLogic.BetChoice _choice,
        uint _chips
    ) external {
        if (_roundId == 0 || _roundId > roundCount) revert UnknownRound();
        if (bets[_roundId].status != BetStatus.NONE) revert AlreadyBet();
        if (_chips == 0) revert ZeroValue();
        if (_chips < MIN_BET_CHIPS) revert BetTooSmall();
        if (GameLogic.gameFor(_choice) != _game) revert InvalidChoice();
        if (_chips > chips(msg.sender)) revert InsufficientBalance();

        uint amount = _chips * CHIP_VALUE;
        uint remainingCredits = totalCredits - amount;
        uint newReserved = reserved + GameLogic.maxPayout(_choice, amount);
        if (address(this).balance < newReserved + remainingCredits) revert BankTooSmall();

        credits[msg.sender] -= amount;
        totalCredits = remainingCredits;
        reserved = newReserved;
        uint deadline = block.timestamp + REVEAL_WINDOW;
        bets[_roundId] = Bet({
            player: msg.sender,
            amount: amount,
            playerSeed: _playerSeed,
            deadline: deadline,
            status: BetStatus.ACTIVE,
            game: _game,
            choice: _choice
        });

        emit BetPlaced(
            _roundId,
            msg.sender,
            amount,
            _playerSeed,
            deadline,
            _game,
            _choice
        );
    }

    function deposit() external payable {
        if (msg.value == 0) revert ZeroValue();
        if (msg.value % CHIP_VALUE != 0) revert InvalidDeposit();

        _credit(msg.sender, msg.value);
        emit Deposited(msg.sender, msg.value);
    }

    function reveal(uint _roundId, bytes32 _secret) external onlyCroupier {
        Bet storage bet = bets[_roundId];
        if (bet.status != BetStatus.ACTIVE) revert BetNotActive();
        if (bet.deadline < block.timestamp) revert RevealExpired();
        if (!verifySecret(_secret, commitments[_roundId])) revert WrongSecret();

        bytes32 hash = keccak256(abi.encode(_secret, bet.playerSeed));
        GameLogic.BetChoice result = GameLogic.outcome(bet.game, uint(hash));
        uint maxPayout = GameLogic.maxPayout(bet.choice, bet.amount);
        uint payout = result == bet.choice ? maxPayout : 0;

        bet.status = BetStatus.SETTLED;
        reserved -= maxPayout;

        if (payout != 0) _credit(bet.player, payout);

        emit RoundSettled(_roundId, bet.player, _secret, payout, bet.game, result);
    }

    function refund(uint _roundId) external {
        Bet storage bet = bets[_roundId];
        if (bet.status != BetStatus.ACTIVE) revert BetNotActive();
        if (msg.sender != bet.player) revert OnlyPlayer();
        if (block.timestamp <= bet.deadline) revert RevealStillOpen();

        bet.status = BetStatus.REFUNDED;
        reserved -= GameLogic.maxPayout(bet.choice, bet.amount);

        _credit(bet.player, bet.amount);
        emit BetRefunded(_roundId, bet.player, bet.amount);
    }

    function withdraw(uint _chips) external {
        if (_chips == 0) revert ZeroValue();
        if (_chips > chips(msg.sender)) revert InsufficientBalance();

        uint amount = _chips * CHIP_VALUE;

        credits[msg.sender] -= amount;
        totalCredits -= amount;

        emit Withdrawn(msg.sender, amount);
        _sendETH(amount);
    }

    function chips(address _player) public view returns (uint) {
        return credits[_player] / CHIP_VALUE;
    }

    function _credit(address _player, uint _amount) private {
        credits[_player] += _amount;
        totalCredits += _amount;
    }

    function _sendETH(uint _amount) private {
        (bool success,) = payable(msg.sender).call{value: _amount}("");
        if (!success) revert TransferFailed();
    }
}
