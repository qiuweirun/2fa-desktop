// Typed wrappers around the Go services exposed by Wails.
//
// The generated bindings live in ./bindings and are produced by the Wails
// build. These wrappers keep the components free of binding details and
// give one place to add error handling.

import {
  BackupService,
  CodeService,
  EntryService,
  ExportService,
  VaultService,
  type Entry,
  type Status,
} from "../bindings/github.com/qiuweirun/2fa-desktop/internal/service/index";

export type { Entry, Status };

// The generated bindings mark slices as nullable, which they are in Go.
// This alias is the shape the components work with.
export interface Account {
  id: number;
  name: string;
  account: string;
  issuer: string;
  type: string;
  code: string;
  remain: number;
  tags: string[];
  supported: boolean;
}

// These helpers normalise the generated values so the components never have
// to think about nullability.
export function toAccount(entry: Entry): Account {
  return {
    id: entry.id,
    name: entry.name,
    account: entry.account,
    issuer: entry.issuer,
    type: entry.type,
    code: entry.code,
    remain: entry.remain,
    tags: entry.tags ?? [],
    supported: entry.supported,
  };
}

export function toAccounts(list: Entry[] | null): Account[] {
  return (list ?? []).map(toAccount);
}

export const vault = {
  status: () => VaultService.Status(),
  setup: (password: string) => VaultService.Setup(password),
  unlock: (password: string) => VaultService.Unlock(password),
  unlockWithToken: () => VaultService.UnlockWithToken(),
  lock: () => VaultService.Lock(),
  forgetSession: () => VaultService.ForgetSession(),
  setIdleTimeout: (minutes: number) => VaultService.SetIdleTimeout(minutes),
};

export const entries = {
  list: () => EntryService.List(),
  add: (uri: string) => EntryService.Add(uri),
  addBatch: (text: string) => EntryService.AddBatch(text),
  update: (
    id: number,
    name: string,
    account: string,
    issuer: string,
    tags: string[],
  ) => EntryService.Update(id, name, account, issuer, tags),
  remove: (id: number) => EntryService.Delete(id),
};

export const codes = {
  copy: (id: number) => CodeService.Copy(id),
  copyLatest: () => CodeService.CopyLatest(),
  clear: () => CodeService.ClearClipboard(),
};

export const backup = {
  exportTo: (path: string, passphrase: string) =>
    BackupService.Export(path, passphrase),
  importFrom: (path: string, passphrase: string) =>
    BackupService.Import(path, passphrase),
};

// The exports of the accounts themselves. They hold the secrets in clear
// text, so the backend asks for the master password before it writes.
export const exports = {
  uriTo: (path: string, password: string) =>
    ExportService.ExportURI(path, password),
  qrTo: (path: string, password: string) =>
    ExportService.ExportQR(path, password),
};
