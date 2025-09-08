// Script to seed the mempool with test transactions
// Run this after starting anvil: anvil --block-time 5

const { ethers } = require('ethers');

async function seedTransactions() {
  // Connect to local anvil node
  const provider = new ethers.providers.JsonRpcProvider('http://localhost:8545');
  
  // Get accounts from anvil
  const accounts = await provider.listAccounts();
  console.log(`Found ${accounts.length} accounts`);
  
  if (accounts.length < 2) {
    console.error('Need at least 2 accounts to send transactions');
    return;
  }
  
  const sender = accounts[0];
  const receiver = accounts[1];
  
  // Get sender balance
  const balance = await provider.getBalance(sender.address);
  console.log(`Sender balance: ${ethers.utils.formatEther(balance)} ETH`);
  
  // Create wallet for signing
  const wallet = new ethers.Wallet('0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80', provider);
  
  // Send multiple transactions with different gas prices
  const transactions = [];
  
  for (let i = 0; i < 10; i++) {
    const gasPrice = ethers.utils.parseUnits(`${20 + i * 2}`, 'gwei');
    const tx = {
      to: receiver.address,
      value: ethers.utils.parseEther('0.001'),
      gasLimit: 21000,
      gasPrice: gasPrice,
      nonce: await provider.getTransactionCount(sender.address) + i
    };
    
    try {
      const signedTx = await wallet.signTransaction(tx);
      const txHash = await provider.sendRawTransaction(signedTx);
      transactions.push(txHash);
      console.log(`Sent transaction ${i + 1}: ${txHash}`);
    } catch (error) {
      console.error(`Failed to send transaction ${i + 1}:`, error.message);
    }
  }
  
  console.log(`\nSent ${transactions.length} transactions to mempool`);
  console.log('Transactions:', transactions);
}

// Run the seeding
seedTransactions().catch(console.error);
