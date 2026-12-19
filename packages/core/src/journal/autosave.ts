type Batch<T> = {
  text: string;
  base: number | undefined;
  result: Promise<T>;
  resolve: (value: T) => void;
  reject: (error: unknown) => void;
};

/**
 * Debounce an entry's writes and serialize requests. Calls coalesced into a
 * batch share its result. A newer edit still runs if the previous save fails.
 */
export function createEntryAutosave<T>(write: (text: string, base?: number) => Promise<T>, delay = 400) {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let pending: Batch<T> | undefined;
  let active: Promise<T> | undefined;

  function start() {
    if (!pending || active || timer !== undefined) return;
    const batch = pending;
    pending = undefined;
    active = batch.result;
    void Promise.resolve().then(() => batch.base === undefined
      ? write(batch.text) : write(batch.text, batch.base)).then(batch.resolve, batch.reject).then(() => {
      active = undefined;
      start();
    });
  }

  function clearTimer() {
    clearTimeout(timer);
    timer = undefined;
  }

  return {
    schedule(text: string, base?: number): Promise<T> {
      if (!pending) {
        let resolve!: Batch<T>['resolve'];
        let reject!: Batch<T>['reject'];
        const result = new Promise<T>((ok, fail) => {
          resolve = ok;
          reject = fail;
        });
        pending = { text, base, result, resolve, reject };
      }
      pending.text = text;
      pending.base = base;
      clearTimer();
      timer = setTimeout(() => {
        timer = undefined;
        start();
      }, delay);
      return pending.result;
    },
    flush(): Promise<T | undefined> {
      const result = pending?.result ?? active;
      clearTimer();
      start();
      return result ?? Promise.resolve(undefined);
    },
  };
}
