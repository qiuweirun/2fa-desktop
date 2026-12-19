<script setup lang="ts">
// The dialog for editing an account.
//
// Only the descriptive fields are editable. The secret stays as it is, so
// there is no way to break a working code by accident.
import { onMounted, onUnmounted, ref } from "vue";
import { entries, type Account } from "../api";

const props = defineProps<{
  entry: Account;
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "saved"): void;
}>();

const name = ref(props.entry.name);
const account = ref(props.entry.account);
const issuer = ref(props.entry.issuer);
const tags = ref(props.entry.tags.join(", "));
const error = ref("");
const busy = ref(false);
const nameField = ref<HTMLInputElement | null>(null);

function parseTags(raw: string): string[] {
  return raw
    .split(",")
    .map((tag) => tag.trim())
    .filter((tag) => tag.length > 0);
}

async function save() {
  if (busy.value) return;
  error.value = "";
  busy.value = true;
  try {
    await entries.update(
      props.entry.id,
      name.value.trim(),
      account.value.trim(),
      issuer.value.trim(),
      parseTags(tags.value),
    );
    emit("saved");
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}

function onKey(event: KeyboardEvent) {
  if (event.key === "Escape") {
    event.preventDefault();
    emit("close");
  }
}

onMounted(() => {
  document.addEventListener("keydown", onKey);
  nameField.value?.focus();
  nameField.value?.select();
});

onUnmounted(() => {
  document.removeEventListener("keydown", onKey);
});
</script>

<template>
  <div class="overlay" @click.self="emit('close')">
    <div class="dialog" role="dialog" aria-modal="true" aria-label="Edit account">
      <header>
        <h2>Edit account</h2>
        <button class="icon" aria-label="Close" @click="emit('close')">✕</button>
      </header>

      <div class="body">
        <label for="edit-name">Name</label>
        <input
          id="edit-name"
          ref="nameField"
          v-model="name"
          type="text"
          placeholder="GitHub"
        />

        <label for="edit-account">Account</label>
        <input
          id="edit-account"
          v-model="account"
          type="text"
          placeholder="alice@example.com"
          spellcheck="false"
        />

        <label for="edit-issuer">Issuer</label>
        <input
          id="edit-issuer"
          v-model="issuer"
          type="text"
          placeholder="GitHub"
        />

        <label for="edit-tags">Tags</label>
        <input
          id="edit-tags"
          v-model="tags"
          type="text"
          placeholder="work, personal"
          spellcheck="false"
        />
        <p class="hint">Separate the tags with commas.</p>
      </div>

      <p v-if="error" class="error" role="alert">{{ error }}</p>

      <footer>
        <button @click="emit('close')">Cancel</button>
        <button class="primary" :disabled="busy" @click="save">
          {{ busy ? "Saving…" : "Save" }}
        </button>
      </footer>
    </div>
  </div>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.35);
  display: grid;
  place-items: center;
  padding: 24px;
  z-index: 30;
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
  gap: 14px;
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.22);
}

header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

h2 {
  font-size: 15px;
  font-weight: 500;
  margin: 0;
}

.body {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

label {
  font-size: 12px;
  color: var(--text-muted);
  margin-top: 6px;
}

label:first-child {
  margin-top: 0;
}

input {
  font-size: 13px;
}

.hint {
  margin: 4px 0 0;
  font-size: 11px;
  color: var(--text-faint);
}

.error {
  margin: 0;
  color: var(--danger);
  font-size: 13px;
}

footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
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
  padding: 4px 8px;
  color: var(--text-muted);
}
</style>
