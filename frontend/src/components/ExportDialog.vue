<script setup lang="ts">
// The dialog for exporting the vault.
//
// The accounts can be written in the formats other authenticators read,
// so they can be moved to another program or read with a phone camera.
// Those files hold the secrets in clear text. The vault has to be
// unlocked for that, and nothing more is asked: the key of the vault is
// in the memory of the program anyway.
//
// The encrypted backup is the exception. It has a passphrase of its own,
// because it has to stay readable on a machine that never saw the vault.
import { ref } from "vue";
import { Dialogs } from "@wailsio/runtime";

import { backup, exports } from "../api";

const emit = defineEmits<{
  (e: "close"): void;
  (e: "exported", path: string): void;
}>();

type Format = "uri" | "qr" | "backup";

const MIN_LENGTH = 8;

const format = ref<Format>("uri");
const passphrase = ref("");
const error = ref("");
const busy = ref(false);

// The backup has a passphrase of its own, the other two formats are
// written from the unlocked vault.
const isBackup = () => format.value === "backup";

const fileName = () => {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, "0");
  const day = `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}`;
  switch (format.value) {
    case "uri":
      return `2fa-desktop-${day}.txt`;
    case "qr":
      return `2fa-desktop-${day}-qr.zip`;
    default:
      return `2fa-desktop-${day}.2fabak`;
  }
};

const filterName = () =>
  format.value === "uri"
    ? "Text file (*.txt)"
    : format.value === "qr"
      ? "Zip archive (*.zip)"
      : "2FA Desktop backup (*.2fabak)";

const filterPattern = () =>
  format.value === "uri"
    ? "*.txt"
    : format.value === "qr"
      ? "*.zip"
      : "*.2fabak";

// The file dialog reports a cancelled dialog as an error, so the
// cancellation is recognised by its text and is not shown as a failure.
function isCancelled(e: unknown): boolean {
  return /cancel/i.test(String(e));
}

async function run() {
  if (busy.value) return;
  error.value = "";

  if (isBackup() && passphrase.value.length < MIN_LENGTH) {
    error.value = `The passphrase needs at least ${MIN_LENGTH} characters.`;
    return;
  }

  busy.value = true;
  try {
    const path = await Dialogs.SaveFile({
      Title: "Export the accounts",
      Filename: fileName(),
      Filters: [
        {
          DisplayName: filterName(),
          Pattern: filterPattern(),
        },
      ],
      ButtonText: "Export",
    });
    if (!path) {
      // The file dialog was closed without a choice.
      return;
    }

    switch (format.value) {
      case "uri":
        await exports.uriTo(path);
        break;
      case "qr":
        await exports.qrTo(path);
        break;
      default:
        await backup.exportTo(path, passphrase.value);
        break;
    }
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
        <label class="choice">
          <input v-model="format" type="radio" value="uri" />
          <span>
            <strong>Standard text</strong>
            <small>One <code>otpauth://</code> URI per line. Other authenticators read it.</small>
          </span>
        </label>

        <label class="choice">
          <input v-model="format" type="radio" value="qr" />
          <span>
            <strong>QR codes</strong>
            <small>One picture per account, gathered in a zip file. A phone camera reads it.</small>
          </span>
        </label>

        <label class="choice">
          <input v-model="format" type="radio" value="backup" />
          <span>
            <strong>Encrypted backup</strong>
            <small>A <code>.2fabak</code> file for this program alone. It can be restored here.</small>
          </span>
        </label>

        <template v-if="isBackup()">
          <label for="passphrase">Backup passphrase</label>
          <input
            id="passphrase"
            v-model="passphrase"
            type="password"
            autocomplete="new-password"
            :placeholder="`At least ${MIN_LENGTH} characters`"
            @keyup.enter="run"
          />
          <p class="hint">
            The passphrase encrypts the backup file. It is not the master
            password, and without it the file cannot be read.
          </p>
        </template>

        <p v-else class="warning">
          These files hold the secret of every account in clear text. Anyone
          who reads the file can generate the codes forever, so keep it where
          you keep the rest of your accounts.
        </p>
      </div>

      <p v-if="error" class="error" role="alert">{{ error }}</p>

      <footer>
        <button @click="emit('close')">Cancel</button>
        <button
          class="primary"
          :disabled="busy || (isBackup() && passphrase.length < MIN_LENGTH)"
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

.body > label:not(.choice) {
  font-size: 12px;
  color: var(--text-muted);
}

.choice {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  padding: 9px 11px;
  border: 1px solid var(--border);
  border-radius: 10px;
  cursor: pointer;
  user-select: none;
  transition: border-color 0.12s ease, background 0.12s ease;
}

.choice:hover {
  border-color: var(--border-strong);
}

.choice:has(input:checked) {
  border-color: var(--accent);
  background: var(--accent-soft);
}

/* The circle belongs next to the text it belongs to. */
.choice input[type="radio"] {
  flex: none;
  width: 16px;
  height: 16px;
  margin: 3px 0 0;
  accent-color: var(--accent);
  cursor: pointer;
}

.choice span {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.choice strong {
  font-size: 13px;
  font-weight: 500;
}

.choice small {
  font-size: 11px;
  line-height: 1.5;
  color: var(--text-muted);
}

code {
  font-family: var(--mono);
  font-size: 11px;
}

input[type="password"] {
  font-size: 13px;
}

.hint {
  margin: 0;
  font-size: 11px;
  color: var(--text-faint);
}

.warning {
  margin: 4px 0 0;
  padding: 9px 11px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-muted);
  background: var(--accent-soft);
  border-radius: 10px;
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
