import { useSyncExternalStore } from "react";

const subscribe = () => () => {};
export const getClientSnapshot = () => true;
export const getServerSnapshot = () => false;

// false saat render server dan selama hidrasi, true setelah komponen aktif di client.
// Dipakai untuk menonaktifkan submit form sensitif sebelum onSubmit (preventDefault) terpasang,
// supaya browser tidak mengirim form secara native.
export function useHydrated() {
  return useSyncExternalStore(subscribe, getClientSnapshot, getServerSnapshot);
}
