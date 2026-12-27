pragma solidity ^0.8.10;

import {Script} from "forge-std/Script.sol";
import {console2} from "forge-std/console2.sol";
import {ChainLuck} from "../src/ChainLuck.sol";

contract Deploy is Script {
    uint private constant LOCAL_CHAIN_ID = 31337;
    uint private constant INITIAL_BANK = 100 ether;

    error WrongChain(uint chainId);
    error MissingCroupier();

    function run() external {
        if (block.chainid != LOCAL_CHAIN_ID) revert WrongChain(block.chainid);

        address[] memory accounts = abi.decode(vm.rpc("eth_accounts", "[]"), (address[]));
        if (accounts.length < 2) revert MissingCroupier();

        vm.startBroadcast(accounts[1]);

        ChainLuck casino = new ChainLuck();
        casino.fund{value: INITIAL_BANK}();

        vm.stopBroadcast();

        assert(casino.croupier() == accounts[1]);
        assert(address(casino).balance == INITIAL_BANK);

        console2.log("CASINO_ADDRESS", address(casino));
        console2.log("CROUPIER", casino.croupier());
        console2.log("BANK_ETH", address(casino).balance / 1 ether);
    }
}