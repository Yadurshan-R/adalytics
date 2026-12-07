<!-- TvlCell: a token's total value locked (every pool it is in, on every DEX
     the app reads) and, under it, its change over 24 hours, the way
     Minswap's market page shows TVL. -->
<script setup>
import { formatCompact } from '../format.js'
import { signedPct, changeTone } from '../listSort.js'

defineProps({ token: { type: Object, required: true } })
</script>

<template>
  <span>{{ token.tvl_ada ? formatCompact(token.tvl_ada) : '—' }}</span>
  <small v-if="token.tvl_change_24h != null" class="change" :class="changeTone(token.tvl_change_24h)">{{ signedPct(token.tvl_change_24h) }}</small>
</template>

<style scoped>
.change { display: block; font-size: 12px; margin-top: 2px; }
</style>
