<!-- The first load: only "Loading", a big percentage and a bar, in the
     middle of the page (the list page hides its tabs and search meanwhile).
     Prices show as soon as the newest hour is read; the rest of the 24 hours
     loads after, shown by the bar above the token list. -->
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
.box { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 16px; min-height: 60vh; padding: 48px 16px; }
.title { font-size: 20px; font-weight: 600; color: var(--muted); }
.pct { font-size: 72px; font-weight: 700; letter-spacing: -0.02em; line-height: 1; }
.bar { width: min(420px, 80%); height: 10px; border-radius: 5px; background: var(--chip); overflow: hidden; }
.bar > span { display: block; height: 100%; border-radius: 4px; background: var(--bull); transition: width 0.6s ease; }
@media (prefers-reduced-motion: reduce) { .bar > span { transition: none; } }
</style>
