<script setup lang="ts">
// The main view: the list of accounts, the search box and the actions.
import { computed, onMounted, onUnmounted, ref } from "vue";
import { Events } from "@wailsio/runtime";

import { codes, entries, toAccounts, vault, type Account } from "./api";
import AddDialog from "./components/AddDialog.vue";
import ConfirmDialog from "./components/ConfirmDialog.vue";
import EditDialog from "./components/EditDialog.vue";
import EntryList from "./components/EntryList.vue";
import ExportDialog from "./components/ExportDialog.vue";
import SetupView from "./components/SetupView.vue";
import UnlockView from "./components/UnlockView.vue";

const ready = ref(false);
const initialized = ref(true);
const unlocked = ref(false);
const list = ref<Account[]>([]);
const query = ref("");
const notice = ref("");
const showAdd = ref(false);
const showEdit = ref(false);
const showExport = ref(false);
const editing = ref<Account | null>(null);
const pendingDelete = ref<Account | null>(null);
const deleting = ref(false);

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

function openEdit(entry: Account) {
  editing.value = entry;
  showEdit.value = true;
}

function onExported(path: string) {
  showExport.value = false;
  flash(`Backup exported to ${path}`);
}

function cancelDelete() {
  pendingDelete.value = null;
}

async function confirmDelete() {
  const entry = pendingDelete.value;
  if (!entry || deleting.value) return;
  deleting.value = true;
  try {
    await entries.remove(entry.id);
    pendingDelete.value = null;
    await refresh();
  } catch (e) {
    flash(String(e));
  } finally {
    deleting.value = false;
  }
}

async function onCreated() {
  initialized.value = true;
  unlocked.value = true;
  await refresh();
}

async function onUnlocked() {
  unlocked.value = true;
  await refresh();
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

  if (status.initialized && status.unlocked) {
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

  <SetupView
    v-else-if="!initialized"
    @created="onCreated"
  />

  <UnlockView v-else-if="!unlocked" @unlocked="onUnlocked" />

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
      <button
        class="icon"
        title="Export the vault as a backup"
        aria-label="Export the vault as a backup"
        @click="showExport = true"
      >⬇</button>
      <button
        class="icon"
        title="Lock the vault"
        aria-label="Lock the vault"
        @click="lock"
      >🔒</button>
    </header>

    <p v-if="notice" class="notice" role="status">{{ notice }}</p>

    <div class="content">
      <ul v-if="filtered.length" class="list">
        <EntryList
          v-for="entry in filtered"
          :key="entry.id"
          :entry="entry"
          @copy="copy"
          @edit="openEdit"
          @remove="pendingDelete = $event"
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

    <ExportDialog
      v-if="showExport"
      @close="showExport = false"
      @exported="onExported"
    />

    <EditDialog
      v-if="showEdit && editing"
      :entry="editing"
      @close="showEdit = false"
      @saved="refresh(); showEdit = false"
    />

    <ConfirmDialog
      v-if="pendingDelete"
      title="Delete this account?"
      :message="`${pendingDelete.name || pendingDelete.account || 'This account'} will be removed from the vault. This cannot be undone.`"
      confirm-label="Delete"
      danger
      @confirm="confirmDelete"
      @cancel="cancelDelete"
    />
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
</style>
