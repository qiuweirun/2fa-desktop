<script setup lang="ts">
// The dialog for exporting the vault as an encrypted backup.
//
// The file holds the secrets of every account, so it is encrypted with a
// passphrase of the user. The passphrase is not the master password: a
// backup has to be restorable on a machine that never saw the vault.
import { ref } from "vue";
import { Dialogs } from "@wailsio/runtime";

import { backup } from "../api";

const emit = defineEmits<{
  (e: "close"): void;
  (e: "exported", path: string): void;
}>();

// The shortest passphrase the backup accepts.
const MIN_LENGTH = 8;

const passphrase = ref("");
const repeat = ref("");
const error = ref("");
const busy = ref(false);

// The name the file dialog starts with, so the file is not called
// "backup" but carries the day it was made.
function suggestedName(): string {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, "0");
  const day = `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}`;
  return `2fa-desktop-${day}.2fabak`;
}

// The file dialog reports a cancelled dialog as an error, so the
// cancellation is recognised by its text and is not shown as a failure.
function isCancelled(e: unknown): boolean {
  return /cancel/i.test(String(e));
}

async function run() {
  if (busy.value) return;
  error.value = "";

  const value = passphrase.value;
  if (value.length < MIN_LENGTH) {
    error.value = `The passphrase needs at least ${MIN_LENGTH} characters.`;
    return;
  }
  if (value !== repeat.value) {
    error.value = "The two passphrases are not the same.";
    return;
  }

  busy.value = true;
  try {
    const path = await Dialogs.SaveFile({
      Title: "Export the backup",
      Filename: suggestedName(),
      Filters: [
        {
          DisplayName: "2FA Desktop backup (*.2fabak)",
          Pattern: "*.2fabak",
        },
      ],
      ButtonText: "Export",
    });
    if (!path) {
      // The file dialog was closed without a choice.
      return;
    }
    await backup.exportTo(path, value);
    emit("exported", path);
  } catch (e) {
    if (isCancelled(e)) {
      return;
    }
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <div class="overlay" @click.self="emit('close')">
    <div class="dialog" role="dialog" aria-modal="true">
      <header>
        <h2>Export the vault</h2>
        <button class="icon" aria-label="Close" @click="emit('close')">✕</button>
      </header>

      <div class="body">
        <p>
          The backup holds every account in plain text, so it is encrypted
          with the passphrase below. It is not the master password, and
          without it the file cannot be read.
        </p>

        <label for="passphrase">Passphrase</label>
        <input
          id="passphrase"
          v-model="passphrase"
          type="password"
          autocomplete="new-password"
          :placeholder="`At least ${MIN_LENGTH} characters`"
        />

        <label for="repeat">Repeat the passphrase</label>
        <input
          id="repeat"
          v-model="repeat"
          type="password"
          autocomplete="new-password"
          @keyup.enter="run"
        />
      </div>

      <p v-if="error" class="error" role="alert">{{ error }}</p>

      <footer>
        <button @click="emit('close')">Cancel</button>
        <button
          class="primary"
          :disabled="busy || !passphrase || !repeat"
          @click="run"
        >
          {{ busy ? "Exporting…" : "Export" }}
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

.body {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.body p {
  margin: 0 0 4px;
  font-size: 13px;
  color: var(--text-muted);
}

label {
  font-size: 12px;
  color: var(--text-muted);
}

input {
  font-size: 13px;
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
