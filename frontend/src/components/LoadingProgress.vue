<!-- The first load: "Loading", a percentage and a bar. Prices show as soon
     as the newest hour is read; the rest of the 24 hours loads after, shown
     by the bar above the token list. -->
<script setup>
defineProps({
  loading: { type: Object, required: true }, // { percent } (the backend also sends its steps; not shown)
})
</script>

<template>
  <div class="box" role="progressbar" aria-label="Loading" :aria-valuenow="loading.percent" aria-valuemin="0" aria-valuemax="100">
    <span class="title">Loading</span>
    <span class="pct num">{{ loading.percent }}%</span>
    <span class="bar"><span :style="{ width: Math.max(loading.percent, 1) + '%' }"></span></span>
  </div>
</template>

<style scoped>
.box { display: flex; flex-direction: column; align-items: center; gap: 10px; padding: 48px 16px; border-radius: 12px; background: var(--panel); }
.title { font-size: 15px; font-weight: 600; color: var(--muted); }
.pct { font-size: 40px; font-weight: 700; letter-spacing: -0.02em; }
.bar { width: min(320px, 80%); height: 8px; border-radius: 4px; background: var(--chip); overflow: hidden; }
.bar > span { display: block; height: 100%; border-radius: 4px; background: var(--bull); transition: width 0.6s ease; }
@media (prefers-reduced-motion: reduce) { .bar > span { transition: none; } }
</style>
