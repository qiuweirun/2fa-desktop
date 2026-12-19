<script setup lang="ts">
// The dialog for adding accounts: a QR image, an otpauth URI or a batch of
// them.
import { ref } from "vue";
import { entries } from "../api";

const emit = defineEmits<{
  (e: "close"): void;
  (e: "added"): void;
}>();

const tab = ref<"uri" | "batch">("uri");
const uri = ref("");
const batch = ref("");
const error = ref("");
const busy = ref(false);

async function add() {
  if (busy.value) return;
  error.value = "";
  busy.value = true;
  try {
    if (tab.value === "uri") {
      await entries.add(uri.value.trim());
    } else {
      const count = await entries.addBatch(batch.value);
      if (count === 0) {
        error.value = "No valid otpauth:// URI was found.";
        busy.value = false;
        return;
      }
    }
    emit("added");
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}

function onFile(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  error.value = "";
  const reader = new FileReader();
  reader.onload = async () => {
    const data = String(reader.result ?? "");
    const match = data.match(/otpauth:\/\/[^\s"'<>\]]+/i);
    if (!match) {
      error.value = "No otpauth:// URI was found in that file.";
      return;
    }
    uri.value = match[0];
    tab.value = "uri";
    busy.value = true;
    try {
      await entries.add(uri.value);
      emit("added");
    } catch (e) {
      error.value = String(e);
    } finally {
      busy.value = false;
    }
  };
  reader.readAsText(file);
}
</script>

<template>
  <div class="overlay" @click.self="emit('close')">
    <div class="dialog" role="dialog" aria-modal="true">
      <header>
        <h2>Add an account</h2>
        <button class="icon" aria-label="Close" @click="emit('close')">✕</button>
      </header>

      <div class="tabs">
        <button :class="{ active: tab === 'uri' }" @click="tab = 'uri'">
          Single URI
        </button>
        <button :class="{ active: tab === 'batch' }" @click="tab = 'batch'">
          Batch
        </button>
      </div>

      <div v-if="tab === 'uri'" class="body">
        <label for="uri">otpauth:// URI</label>
        <textarea
          id="uri"
          v-model="uri"
          rows="3"
          placeholder="otpauth://totp/GitHub:alice@example.com?secret=..."
          spellcheck="false"
        />
        <label class="file">
          Or pick a file that contains a QR code
          <input type="file" accept="image/*,.txt" @change="onFile" />
        </label>
      </div>

      <div v-else class="body">
        <label for="batch">One URI per line</label>
        <textarea
          id="batch"
          v-model="batch"
          rows="6"
          placeholder="otpauth://totp/..."
          spellcheck="false"
        />
      </div>

      <p v-if="error" class="error" role="alert">{{ error }}</p>

      <footer>
        <button @click="emit('close')">Cancel</button>
        <button
          class="primary"
          :disabled="busy || (tab === 'uri' ? !uri.trim() : !batch.trim())"
          @click="add"
        >
          {{ busy ? "Adding…" : "Add" }}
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
  z-index: 20;
}

.dialog {
  width: 100%;
  max-width: 460px;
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

.tabs {
  display: flex;
  gap: 6px;
}

.tabs button {
  font-size: 13px;
  padding: 4px 10px;
}

.tabs button.active {
  border-color: var(--accent);
  color: var(--accent);
  background: var(--accent-soft);
}

.body {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

label {
  font-size: 12px;
  color: var(--text-muted);
}

textarea {
  resize: vertical;
  font-family: var(--mono);
  font-size: 12px;
}

label.file {
  display: flex;
  flex-direction: column;
  gap: 6px;
  cursor: pointer;
}

label.file input {
  font-size: 12px;
  padding: 6px;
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
