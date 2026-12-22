/** The web player's library lives in IndexedDB, which has room for artwork. */
const DATABASE = 'icetray';
const STORE = 'kv';
const KEY = 'state';
const LEGACY_KEY = 'icetray.webplayer';

let database: Promise<IDBDatabase> | null = null;

function open(): Promise<IDBDatabase> {
  database ??= new Promise((resolve, reject) => {
    const request = indexedDB.open(DATABASE, 1);
    request.onupgradeneeded = () => request.result.createObjectStore(STORE);
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
  return database;
}

function transaction<T>(mode: IDBTransactionMode, run: (store: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  return open().then(
    (db) =>
      new Promise<T>((resolve, reject) => {
        const tx = db.transaction(STORE, mode);
        const request = run(tx.objectStore(STORE));
        tx.oncomplete = () => resolve(request.result);
        tx.onabort = () => reject(tx.error ?? new Error('Storage is full or unavailable.'));
      }),
  );
}

/** Loads saved state, moving a library from the old localStorage format if needed. */
export async function loadState<T>(): Promise<Partial<T> | null> {
  try {
    const saved = await transaction<Partial<T> | undefined>('readonly', (store) => store.get(KEY));
    if (saved) return saved;
  } catch {
    // Fall through to localStorage, for browsers that block IndexedDB.
  }
  try {
    const legacy = localStorage.getItem(LEGACY_KEY);
    return legacy ? (JSON.parse(legacy) as Partial<T>) : null;
  } catch {
    return null;
  }
}

export async function saveState<T>(state: T): Promise<void> {
  await transaction('readwrite', (store) => store.put(state, KEY));
  localStorage.removeItem(LEGACY_KEY);
}
