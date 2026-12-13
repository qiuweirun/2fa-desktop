<script setup lang="ts">
// The main view: the list of accounts, the search box and the actions.
import { computed, onMounted, onUnmounted, ref } from "vue";
import { Events } from "@wailsio/runtime";

import { codes, entries, toAccounts, vault, type Account } from "./api";
import AddDialog from "./components/AddDialog.vue";
import EntryList from "./components/EntryList.vue";
import UnlockView from "./components/UnlockView.vue";

const ready = ref(false);
const initialized = ref(true);
const unlocked = ref(false);
const list = ref<Account[]>([]);
const query = ref("");
const notice = ref("");
const showAdd = ref(false);
const showSetup = ref(false);
const password = ref("");
const setupError = ref("");
const busy = ref(false);

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase();
  if (!q) return list.value;
  return list.value.filter((e) =>
    [e.name, e.account, e.issuer, ...e.tags]
      .join(" ")
      .toLowerCase()
      .includes(q),
  );
});

function flash(text: string) {
  notice.value = text;
  window.setTimeout(() => {
    if (notice.value === text) notice.value = "";
  }, 2200);
}

async function refresh() {
  if (!unlocked.value) return;
  try {
    list.value = toAccounts(await entries.list());
  } catch (e) {
    // The vault may have been locked in the meantime.
    void e;
  }
}

async function copy(id: number) {
  try {
    await codes.copy(id);
    flash("Code copied. The clipboard clears in 30 seconds.");
  } catch (e) {
    flash(String(e));
  }
}

async function remove(entry: Account) {
  if (!window.confirm(`Delete ${entry.name || entry.account}?`)) return;
  try {
    await entries.remove(entry.id);
    await refresh();
  } catch (e) {
    flash(String(e));
  }
}

async function setupVault() {
  if (busy.value) return;
  setupError.value = "";
  busy.value = true;
  try {
    await vault.setup(password.value);
    password.value = "";
    showSetup.value = false;
    initialized.value = true;
    unlocked.value = true;
    await refresh();
  } catch (e) {
    setupError.value = String(e);
  } finally {
    busy.value = false;
  }
}

async function lock() {
  await vault.lock();
  unlocked.value = false;
  list.value = [];
}

onMounted(async () => {
  const status = await vault.status();
  initialized.value = status.initialized;
  unlocked.value = status.unlocked;

  if (!status.initialized) {
    showSetup.value = true;
  } else if (status.unlocked) {
    await refresh();
  }

  ready.value = true;

  // The backend ticks every second so the remaining time stays accurate.
  Events.On("vault:tick", () => {
    void refresh();
  });
  Events.On("vault:locked", () => {
    unlocked.value = false;
    list.value = [];
  });
});

onUnmounted(() => {
  Events.Off("vault:tick");
  Events.Off("vault:locked");
});
</script>

<template>
  <div v-if="!ready" class="loading">Loading…</div>

  <UnlockView v-else-if="!unlocked" @unlocked="refresh()" />

  <div v-else class="app">
    <header class="topbar">
      <input
        v-model="query"
        type="search"
        class="search"
        placeholder="Search accounts or tags"
        spellcheck="false"
      />
      <button class="primary" @click="showAdd = true">Add</button>
      <button class="icon" title="Lock the vault" @click="lock">🔒</button>
    </header>

    <p v-if="notice" class="notice" role="status">{{ notice }}</p>

    <div class="content">
      <ul v-if="filtered.length" class="list">
        <EntryList
          v-for="entry in filtered"
          :key="entry.id"
          :entry="entry"
          @copy="copy"
          @remove="remove"
        />
      </ul>

      <div v-else-if="query" class="empty">
        <p>Nothing matches “{{ query }}”.</p>
      </div>

      <div v-else class="empty">
        <p>No accounts yet.</p>
        <button class="primary" @click="showAdd = true">Add your first account</button>
        <p class="hint">
          Paste an <code>otpauth://</code> URI, or pick an image that contains a
          QR code.
        </p>
      </div>
    </div>

    <AddDialog v-if="showAdd" @close="showAdd = false" @added="refresh(); showAdd = false" />

    <div v-if="showSetup" class="overlay">
      <div class="dialog" role="dialog" aria-modal="true">
        <h2>Create your vault</h2>
        <p class="hint">
          This password protects every secret. It cannot be recovered, so keep
          it somewhere safe.
        </p>
        <input
          v-model="password"
          type="password"
          placeholder="Master password (at least 8 characters)"
          autocomplete="new-password"
          @keyup.enter="setupVault"
        />
        <p v-if="setupError" class="error" role="alert">{{ setupError }}</p>
        <div class="row">
          <button class="primary" :disabled="busy || password.length < 8" @click="setupVault">
            {{ busy ? "Creating…" : "Create vault" }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.loading {
  height: 100%;
  display: grid;
  place-items: center;
  color: var(--text-muted);
}

.app {
  height: 100%;
  display: flex;
  flex-direction: column;
}

.topbar {
  display: flex;
  gap: 8px;
  align-items: center;
  padding: 12px 14px;
  border-bottom: 1px solid var(--border);
}

.search {
  flex: 1;
}

button.primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
  font-weight: 500;
}

button.primary:hover:not(:disabled) {
  color: #fff;
  filter: brightness(1.08);
}

button.icon {
  border: none;
  background: none;
  padding: 6px 8px;
}

.notice {
  margin: 0;
  padding: 7px 14px;
  font-size: 12px;
  color: var(--accent);
  background: var(--accent-soft);
  border-bottom: 1px solid var(--border);
}

.content {
  flex: 1;
  overflow-y: auto;
}

.list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.empty {
  padding: 48px 24px;
  text-align: center;
  color: var(--text-muted);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.empty p {
  margin: 0;
}

.hint {
  font-size: 12px;
  color: var(--text-faint);
  max-width: 320px;
}

.overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.35);
  display: grid;
  place-items: center;
  padding: 24px;
  z-index: 20;
}

.dialog {
  width: 100%;
  max-width: 420px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 14px;
  padding: 18px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.22);
}

.dialog h2 {
  font-size: 15px;
  font-weight: 500;
  margin: 0;
}

.dialog .hint {
  margin: 0;
}

.row {
  display: flex;
  justify-content: flex-end;
}

.error {
  margin: 0;
  color: var(--danger);
  font-size: 13px;
}
</style>
