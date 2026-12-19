<script setup lang="ts">
// One account row: the name, the code and the remaining time.
import { computed } from "vue";
import type { Account } from "../api";

const props = defineProps<{
  entry: Account;
}>();

const tags = computed(() => props.entry.tags ?? []);

const emit = defineEmits<{
  (e: "copy", id: number): void;
  (e: "edit", entry: Account): void;
  (e: "remove", entry: Account): void;
}>();

// The ring shows how much of the current period is left.
const progress = computed(() => {
  if (!props.entry.supported) return 0;
  return Math.max(0, Math.min(100, (props.entry.remain / 30) * 100));
});

const urgent = computed(() => props.entry.remain <= 5);
</script>

<template>
  <li class="entry" :class="{ urgent }">
    <div class="info">
      <div class="name-row">
        <span class="name">{{ entry.name || entry.issuer || entry.account }}</span>
        <span v-if="entry.issuer && entry.name && entry.issuer !== entry.name" class="issuer">
          {{ entry.issuer }}
        </span>
      </div>
      <div v-if="entry.account" class="account">{{ entry.account }}</div>
      <div v-if="tags.length" class="tags">
        <span v-for="tag in tags" :key="tag" class="tag">{{ tag }}</span>
      </div>
    </div>

    <button
      v-if="entry.supported"
      class="code"
      :class="{ urgent }"
      :title="`Copy the code of ${entry.name}`"
      @click="emit('copy', entry.id)"
    >
      <span class="digits mono">{{ entry.code }}</span>
      <span class="ring" :style="{ '--progress': progress + '%' }">
        <span class="remain mono">{{ entry.remain }}</span>
      </span>
    </button>

    <div v-else class="unsupported">HOTP</div>

    <div class="actions">
      <button
        class="icon"
        title="Edit"
        aria-label="Edit"
        @click="emit('edit', entry)"
      >✎</button>
      <button
        class="icon danger"
        title="Delete"
        aria-label="Delete"
        @click="emit('remove', entry)"
      >🗑</button>
    </div>
  </li>
</template>

<style scoped>
.entry {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--border);
}

.entry:last-child {
  border-bottom: none;
}

.info {
  flex: 1;
  min-width: 0;
}

.name-row {
  display: flex;
  align-items: baseline;
  gap: 6px;
}

.name {
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.issuer {
  font-size: 12px;
  color: var(--text-faint);
  white-space: nowrap;
}

.account {
  font-size: 12px;
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.tags {
  display: flex;
  gap: 4px;
  margin-top: 4px;
  flex-wrap: wrap;
}

.tag {
  font-size: 11px;
  color: var(--text-muted);
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: 999px;
  padding: 0 7px;
}

button.code {
  display: flex;
  align-items: center;
  gap: 8px;
  border: none;
  background: none;
  padding: 4px 6px;
  border-radius: var(--radius);
}

button.code:hover:not(:disabled) {
  background: var(--accent-soft);
}

.digits {
  font-size: 20px;
  letter-spacing: 2px;
  font-variant-numeric: tabular-nums;
}

.ring {
  --progress: 0%;
  width: 30px;
  height: 30px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  background: conic-gradient(
    var(--accent) var(--progress),
    var(--border) var(--progress)
  );
  position: relative;
}

.ring::after {
  content: "";
  position: absolute;
  inset: 3px;
  border-radius: 50%;
  background: var(--surface);
}

.remain {
  position: relative;
  z-index: 1;
  font-size: 11px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}

.urgent .digits {
  color: var(--danger);
}

.urgent .ring {
  background: conic-gradient(
    var(--danger) var(--progress),
    var(--border) var(--progress)
  );
}

.unsupported {
  font-size: 11px;
  color: var(--warn);
  border: 1px solid currentColor;
  border-radius: 999px;
  padding: 1px 8px;
}

.actions {
  display: flex;
  gap: 2px;
  opacity: 0;
  transition: opacity 0.12s ease;
}

.entry:hover .actions {
  opacity: 1;
}

button.icon {
  border: none;
  background: none;
  padding: 4px 6px;
  font-size: 13px;
  line-height: 1;
}

button.icon.danger:hover:not(:disabled) {
  color: var(--danger);
}
</style>
