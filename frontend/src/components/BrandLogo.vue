<template>
  <span class="brand">
    <svg viewBox="-32 -32 64 64" aria-hidden="true">
      <path
        v-for="angle in [45, 135, 225, 315]"
        :key="angle"
        :transform="`rotate(${angle})`"
        d="M10 -16 V-25 A10 10 0 0 0 -10 -25 V-4 A10 10 0 0 0 10 -4"
      />
    </svg>
    ChainLuck
  </span>
</template>

<style scoped>
.brand {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.32em;
  font:
    bold clamp(1.5rem, 3vw, 1.94rem) / 1 Georgia,
    serif;
  letter-spacing: -0.05em;
}

svg {
  width: 1.42em;
  height: 1.42em;
  fill: none;
  stroke: var(--logo-color, currentColor);
  stroke-width: 5;
  stroke-linecap: round;
}
</style>
