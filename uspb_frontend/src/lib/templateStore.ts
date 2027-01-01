/**
 * Browser-only IndexedDB persistence for an optional blank Environmental Certificate
 * scan image. Stored locally in the officer's browser (never uploaded to the server)
 * so officers only need to choose/change the blank scan image once.
 */

const DB_NAME = "uspb_envcert_template_db";
const STORE_NAME = "templates";
const TEMPLATE_KEY = "blank_certificate_scan";

export interface SavedTemplateImage {
  blob: Blob;
  name: string;
  updatedAt: string;
}

function openTemplateDB(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    if (typeof indexedDB === "undefined") {
      reject(new Error("IndexedDB not available"));
      return;
    }
    const req = indexedDB.open(DB_NAME, 1);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(STORE_NAME)) {
        db.createObjectStore(STORE_NAME);
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error || new Error("Failed to open template store"));
  });
}

export async function loadSavedCertificateTemplate(): Promise<SavedTemplateImage | null> {
  try {
    const db = await openTemplateDB();
    return await new Promise((resolve, reject) => {
      const tx = db.transaction(STORE_NAME, "readonly");
      const req = tx.objectStore(STORE_NAME).get(TEMPLATE_KEY);
      req.onsuccess = () => resolve((req.result as SavedTemplateImage) || null);
      req.onerror = () => reject(req.error);
      tx.oncomplete = () => db.close();
    });
  } catch {
    return null;
  }
}

export async function saveCertificateTemplate(file: File): Promise<SavedTemplateImage> {
  const record: SavedTemplateImage = {
    blob: file,
    name: file.name,
    updatedAt: new Date().toISOString(),
  };
  const db = await openTemplateDB();
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, "readwrite");
    tx.objectStore(STORE_NAME).put(record, TEMPLATE_KEY);
    tx.oncomplete = () => {
      db.close();
      resolve();
    };
    tx.onerror = () => {
      db.close();
      reject(tx.error || new Error("Failed to save template image"));
    };
  });
  return record;
}

export async function clearCertificateTemplate(): Promise<void> {
  try {
    const db = await openTemplateDB();
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(STORE_NAME, "readwrite");
      tx.objectStore(STORE_NAME).delete(TEMPLATE_KEY);
      tx.oncomplete = () => {
        db.close();
        resolve();
      };
      tx.onerror = () => {
        db.close();
        reject(tx.error);
      };
    });
  } catch {
    // Ignore cleanup errors on restricted browsers.
  }
}
