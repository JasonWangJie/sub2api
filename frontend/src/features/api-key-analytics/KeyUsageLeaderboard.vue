<template>
  <ol v-if="podium.length" class="podium">
    <li v-for="(entry, index) in podium" :key="entry.name" class="podium-place" :class="'podium-place--' + (index + 1)">
      <span v-if="index === 0" class="podium-medallion" aria-hidden="true">
        <Icon name="trophy" size="sm" />
      </span>
      <div class="podium-identity">
        <span class="podium-name">{{ entry.name }}</span>
        <span class="podium-total">{{ tokenBillions(entry.tokens, locale) }}</span>
      </div>
      <span class="podium-step">
        <span class="sr-only">{{ t('apiKeyAnalytics.rank', { rank: index + 1 }) }}</span>
        <span class="podium-number" aria-hidden="true">{{ '0' + (index + 1) }}</span>
      </span>
    </li>
  </ol>

  <ol v-if="rows.length" class="ladder" :start="offset + 1">
    <li v-for="(entry, index) in rows" :key="entry.name">
      <span class="ladder-rank">
        <span class="sr-only">{{ t('apiKeyAnalytics.rank', { rank: offset + index + 1 }) }}</span>
        <span aria-hidden="true">{{ String(offset + index + 1).padStart(2, '0') }}</span>
      </span>
      <div class="ladder-entry">
        <span class="ladder-name">{{ entry.name }}</span>
        <span class="ladder-track" aria-hidden="true">
          <span :style="{ width: share(entry.tokens) + '%' }"></span>
        </span>
      </div>
      <span class="ladder-total">{{ tokenBillions(entry.tokens, locale) }}</span>
    </li>
  </ol>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { tokenBillions, type NameUsage } from './analytics'

const props = defineProps<{ podium: NameUsage[]; rows: NameUsage[]; offset: number; leaderTokens: bigint }>()
const { t, locale } = useI18n()

function share(tokens: bigint) {
  if (props.leaderTokens <= 0n) return 0
  return Math.min(100, Number(tokens * 10000n / props.leaderTokens) / 100)
}
</script>

<style scoped>
.podium {
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.13fr) minmax(0, 1fr);
  align-items: end;
  gap: clamp(.45rem, 2.5vw, 1.7rem);
  margin: 0;
  padding: clamp(.85rem, 2vw, 1.7rem) clamp(.55rem, 3.5vw, 2.7rem) clamp(.7rem, 2vw, 1.25rem);
  overflow: hidden;
  isolation: isolate;
  list-style: none;
  color: #eefbff;
  border: 1px solid #253e4f;
  border-radius: 1rem;
  background-color: #07101e;
  background-image:
    radial-gradient(ellipse at 50% 20%, rgba(143, 101, 37, .38), transparent 42%),
    radial-gradient(ellipse at 5% 100%, rgba(19, 119, 139, .38), transparent 53%),
    radial-gradient(ellipse at 95% 90%, rgba(74, 51, 114, .37), transparent 51%);
}
.podium::before {
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(rgba(153, 212, 238, .10) 1px, transparent 1px),
    linear-gradient(90deg, rgba(153, 212, 238, .10) 1px, transparent 1px);
  background-size: 23px 23px;
  z-index: -1;
  content: '';
}
.podium::after {
  position: absolute;
  inset: 0 auto 0 50%;
  width: min(43%, 26rem);
  transform: translateX(-50%);
  background: linear-gradient(180deg, rgba(255, 214, 120, .15), rgba(255, 213, 108, .02) 67%, transparent);
  border-inline: 1px solid rgba(255, 218, 131, .16);
  z-index: -1;
  content: '';
}
.podium-place { position: relative; display: flex; flex-direction: column; min-width: 0; align-items: stretch; text-align: center; }
.podium-place--1 {
  grid-column: 2; grid-row: 1;
  --medal: #ffe296; --metal: #5d451e; --metal-shade: #221a18; --halo: rgba(255, 204, 101, .26); --height: clamp(5.1rem, 12vw, 8.1rem);
}
.podium-place--2 {
  grid-column: 1; grid-row: 1;
  --medal: #c7eaff; --metal: #234a66; --metal-shade: #102634; --halo: rgba(123, 210, 252, .19); --height: clamp(3.85rem, 9vw, 6.15rem);
}
.podium-place--3 {
  grid-column: 3; grid-row: 1;
  --medal: #ffd0a8; --metal: #633827; --metal-shade: #291c25; --halo: rgba(250, 146, 95, .16); --height: clamp(2.95rem, 7vw, 4.7rem);
}
.podium-medallion {
  display: grid;
  align-self: center;
  place-items: center;
  width: clamp(1.65rem, 4vw, 2.45rem);
  height: clamp(1.65rem, 4vw, 2.45rem);
  margin-bottom: .5rem;
  color: #ffe296;
  border: 1px solid #b49351;
  border-radius: 50%;
  background: radial-gradient(circle at 50% 17%, #73572c, #271e1a);
  box-shadow: 0 0 1.4rem var(--halo), inset 0 0 0 3px rgba(255, 217, 128, .08);
}
.podium-identity {
  display: grid;
  gap: .18rem;
  justify-items: center;
  margin-bottom: .92rem;
  padding: 0 .1rem;
}
.podium-name { font-weight: 650; font-size: clamp(.72rem, 2.3vw, 1.05rem); line-height: 1.25; overflow-wrap: anywhere; }
.podium-total {
  max-width: 100%;
  color: var(--medal);
  font: 700 clamp(.8rem, 2.6vw, 1.6rem) / 1.12 'Oxanium', 'Sora', ui-monospace, monospace;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}
.podium-step {
  position: relative;
  display: grid;
  place-items: center;
  height: var(--height);
  border: 1px solid var(--halo);
  border-top-color: var(--medal);
  border-radius: .55rem .55rem .28rem .28rem;
  background-color: var(--metal-shade);
  background-image:
    linear-gradient(90deg, transparent 12%, rgba(255, 255, 255, .10) 12%, rgba(255, 255, 255, .10) 13%, transparent 13%, transparent 87%, rgba(255, 255, 255, .10) 87%, rgba(255, 255, 255, .10) 88%, transparent 88%),
    linear-gradient(153deg, var(--metal), var(--metal-shade) 82%);
  color: var(--medal);
  box-shadow: 0 -4px 26px var(--halo), inset 0 3px 0 rgba(255, 255, 255, .12);
  transition: box-shadow .2s ease;
}
.podium-step::before {
  position: absolute;
  inset: -5px 9% auto;
  height: 5px;
  border: 1px solid var(--medal);
  border-radius: 3px 3px 0 0;
  background: var(--metal);
  transform: skewX(-22deg);
  content: '';
}
.podium-step::after { position: absolute; inset: auto 19% .42rem; height: 2px; background: var(--medal); opacity: .35; content: ''; }
.podium-place:hover .podium-step { box-shadow: 0 -5px 35px var(--halo), inset 0 3px 0 rgba(255, 255, 255, .2); }
.podium-number {
  font: 700 calc(var(--height) * .54) / 1 'Oxanium', ui-monospace, monospace;
  letter-spacing: -.065em;
  text-shadow: 0 0 1.15rem var(--halo);
}
.ladder { display: grid; gap: .36rem; padding: 0; margin: .84rem 0 0; list-style: none; }
.ladder li {
  display: grid;
  grid-template-columns: 2.25rem minmax(0, 1fr) clamp(5.3rem, 26%, 8.5rem);
  gap: .55rem;
  align-items: center;
  padding: .38rem .6rem;
  border: 1px solid var(--usage-border, #dce6f0);
  border-radius: .55rem;
  background: var(--usage-surface, #fff);
}
.ladder-rank {
  display: grid;
  place-items: center;
  min-height: 1.55rem;
  border-radius: .33rem;
  background: var(--usage-subtle, #ebf4f8);
  font: 650 .9rem / 1.2 'Oxanium', ui-monospace, monospace;
  color: var(--usage-muted, #496581);
}
.ladder-entry { min-width: 0; display: grid; align-content: center; gap: .25rem; }
.ladder-name { font-size: .86rem; font-weight: 630; overflow-wrap: anywhere; }
.ladder-track { display: block; height: 3px; max-width: 23rem; overflow: hidden; border-radius: 99px; background: var(--usage-subtle, #eaf3f7); }
.ladder-track span { display: block; height: 100%; border-radius: inherit; background: linear-gradient(90deg, #0f8b99, #43ccbc); }
.ladder-total { font: 650 .86rem / 1.2 'Oxanium', 'Sora', ui-monospace, monospace; font-variant-numeric: tabular-nums; color: var(--usage-token, #075d79); text-align: end; overflow-wrap: anywhere; }
@media (prefers-reduced-motion: reduce) { .podium-step { transition: none; } }
</style>
