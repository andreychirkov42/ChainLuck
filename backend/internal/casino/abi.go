package casino

const contractABI = `[
  {
    "type": "function",
    "name": "reveal",
    "stateMutability": "nonpayable",
    "inputs": [
      {
        "name": "roundId",
        "type": "uint256"
      },
      {
        "name": "secret",
        "type": "bytes32"
      }
    ],
    "outputs": []
  },
  {
    "type": "function",
    "name": "commitments",
    "stateMutability": "view",
    "inputs": [
      {
        "name": "roundId",
        "type": "uint256"
      }
    ],
    "outputs": [
      {
        "type": "bytes32"
      }
    ]
  },
  {
    "type": "function",
    "name": "bets",
    "stateMutability": "view",
    "inputs": [
      {
        "name": "roundId",
        "type": "uint256"
      }
    ],
    "outputs": [
      {
        "name": "player",
        "type": "address"
      },
      {
        "name": "amount",
        "type": "uint256"
      },
      {
        "name": "playerSeed",
        "type": "bytes32"
      },
      {
        "name": "deadline",
        "type": "uint256"
      },
      {
        "name": "status",
        "type": "uint8"
      },
      {
        "name": "game",
        "type": "uint8"
      },
      {
        "name": "choice",
        "type": "uint8"
      }
    ]
  },
  {
    "type": "function",
    "name": "croupier",
    "stateMutability": "view",
    "inputs": [],
    "outputs": [
      {
        "type": "address"
      }
    ]
  },
  {
    "type": "function",
    "name": "roundCount",
    "stateMutability": "view",
    "inputs": [],
    "outputs": [
      {
        "type": "uint256"
      }
    ]
  },
  {
    "type": "function",
    "name": "openRound",
    "stateMutability": "nonpayable",
    "inputs": [
      {
        "name": "_commitment",
        "type": "bytes32"
      }
    ],
    "outputs": [
      {
        "type": "uint256"
      }
    ]
  },
  {
    "type": "event",
    "name": "RoundOpened",
    "inputs": [
      {
        "name": "roundId",
        "type": "uint256",
        "indexed": true
      },
      {
        "name": "commitment",
        "type": "bytes32",
        "indexed": false
      }
    ]
  },
  {
    "type": "event",
    "name": "BetPlaced",
    "inputs": [
      {
        "name": "roundId",
        "type": "uint256",
        "indexed": true
      },
      {
        "name": "player",
        "type": "address",
        "indexed": true
      },
      {
        "name": "amount",
        "type": "uint256",
        "indexed": false
      },
      {
        "name": "playerSeed",
        "type": "bytes32",
        "indexed": false
      },
      {
        "name": "deadline",
        "type": "uint256",
        "indexed": false
      },
      {
        "name": "game",
        "type": "uint8",
        "indexed": false
      },
      {
        "name": "choice",
        "type": "uint8",
        "indexed": false
      }
    ]
  },
  {
    "type": "event",
    "name": "RoundSettled",
    "inputs": [
      {
        "name": "roundId",
        "type": "uint256",
        "indexed": true
      },
      {
        "name": "player",
        "type": "address",
        "indexed": true
      },
      {
        "name": "secret",
        "type": "bytes32",
        "indexed": false
      },
      {
        "name": "payout",
        "type": "uint256",
        "indexed": false
      },
      {
        "name": "game",
        "type": "uint8",
        "indexed": false
      },
      {
        "name": "result",
        "type": "uint8",
        "indexed": false
      }
    ]
  },
  {
    "type": "event",
    "name": "BetRefunded",
    "inputs": [
      {
        "name": "roundId",
        "type": "uint256",
        "indexed": true
      },
      {
        "name": "player",
        "type": "address",
        "indexed": true
      },
      {
        "name": "amount",
        "type": "uint256",
        "indexed": false
      }
    ]
  },
  {
    "type": "event",
    "name": "Deposited",
    "inputs": [
      {
        "name": "player",
        "type": "address",
        "indexed": true
      },
      {
        "name": "amount",
        "type": "uint256",
        "indexed": false
      }
    ]
  },
  {
    "type": "event",
    "name": "Withdrawn",
    "inputs": [
      {
        "name": "player",
        "type": "address",
        "indexed": true
      },
      {
        "name": "amount",
        "type": "uint256",
        "indexed": false
      }
    ]
  },
  {
    "type": "event",
    "name": "Funded",
    "inputs": [
      {
        "name": "sender",
        "type": "address",
        "indexed": true
      },
      {
        "name": "amount",
        "type": "uint256",
        "indexed": false
      }
    ]
  }
]`
