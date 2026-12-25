<script setup lang="ts">
import { ref } from 'vue'
import BrandLogo from './BrandLogo.vue'
import LobbyNav from './LobbyNav.vue'
import WalletConnect from './WalletConnect.vue'
import { balanceText } from '../demo'

const contractBalance = ref<string>()
</script>

<template>
  <header class="container">
    <div class="top-bar">
      <BrandLogo />
      <LobbyNav />
      <span class="balance" role="status">
        <svg
          viewBox="0 0 32 32"
          width="28"
          height="28"
          fill="none"
          stroke="var(--color-gold)"
          aria-hidden="true"
        >
          <circle cx="16" cy="16" r="14" />
          <circle cx="16" cy="16" r="11" pathLength="16" stroke-dasharray="1 1" stroke-width="5" />
          <circle cx="16" cy="16" r="8" />
          <path d="M16 11l4 5-4 5-4-5Z" fill="currentColor" /></svg
        >{{ contractBalance ?? 'Локально: ' + balanceText }}</span
      >
      <WalletConnect @chips="contractBalance = $event" />
    </div>
    <h1>Игровой зал</h1>
  </header>
</template>
<style scoped>
.top-bar,
.balance,
h1 {
  display: flex;
  align-items: center;
  gap: 0.625rem;
}
.top-bar {
  --logo-color: var(--color-gold);
  justify-content: space-between;
  flex-wrap: wrap;
  min-height: 88px;
  padding-block: 14px;
  border-bottom: 1px solid var(--color-divider);
}
.balance {
  min-width: 0;
  overflow-wrap: anywhere;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
h1 {
  justify-content: center;
  text-align: center;
  gap: 2%;
  margin: clamp(20px, 3vw, 38px) 0;
}
h1::before,
h1::after {
  content: '';
  width: 14%;
  height: 22px;
  background: var(--color-gold);
  clip-path: polygon(
    0 50%,
    72% 45%,
    76% 32%,
    80% 47%,
    87% 45%,
    90% 12%,
    93% 43%,
    100% 50%,
    93% 57%,
    90% 88%,
    87% 55%,
    80% 53%,
    76% 68%,
    72% 55%
  );
}
h1::after {
  transform: scaleX(-1);
}
@media (max-width: 32rem) {
  .balance {
    gap: 4px;
    font-size: 0.875rem;
  }
  .balance svg {
    width: 21px;
  }
}
@container lobby (width < 18rem) {
  h1 {
    font-size: 1.55rem;
  }
  h1::before,
  h1::after {
    display: none;
  }
}
</style>
