/** How long an answer or the next byte of a stream is waited for. */
export const maxSilence = 45_000;

/** The promise's outcome, or a TypeError like a lost network once maxSilence has passed. */
export async function within<T>(promise: Promise<T>): Promise<T> {
  let timer: ReturnType<typeof setTimeout>;
  const late = new Promise<never>((_, reject) => {
    timer = setTimeout(reject, maxSilence, new TypeError('no answer'));
  });
  try {
    return await Promise.race([promise, late]);
  } finally {
    clearTimeout(timer!);
  }
}

/** The body, given up on after idleMs without a byte or once signal aborts. */
export function watched(body: ReadableStream<Uint8Array>, signal: AbortSignal, idleMs: number): ReadableStream<Uint8Array> {
  const reader = body.getReader();
  return new ReadableStream<Uint8Array>({
    async pull(controller) {
      let drop!: () => void;
      const dropped = new Promise<never>((_, reject) => {
        drop = () => reject(new DOMException('stream dropped', 'AbortError'));
      });
      const timer = setTimeout(drop, idleMs);
      signal.addEventListener('abort', drop);
      try {
        if (signal.aborted) {
          drop();
        }
        const { value, done } = await Promise.race([dropped, reader.read()]);
        if (done) {
          controller.close();
        } else {
          controller.enqueue(value);
        }
      } catch (error) {
        void reader.cancel().catch(() => {});
        controller.error(error);
      } finally {
        clearTimeout(timer);
        signal.removeEventListener('abort', drop);
      }
    },
  });
}
