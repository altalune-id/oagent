export interface ThreadRef { thread: string; run?: string; }
export interface Chats { epoch: number; identity: string; current: ThreadRef; previous?: ThreadRef; }

const idPattern = /^[\w.:@-]{1,128}$/;

function isRef(value: unknown): value is ThreadRef {
  const ref = value as ThreadRef | undefined;
  return typeof ref?.thread === 'string' && idPattern.test(ref.thread)
    && (ref.run === undefined || (typeof ref.run === 'string' && idPattern.test(ref.run)));
}

/** What one widget keeps on the device; it falls back to memory when the browser refuses storage. */
export function createStore(widget: string, storage?: Storage) {
  const prefix = `oagent:widget:${widget}:`;
  const secretKey = `${prefix}visitor`;
  const memory = new Map<string, string>();
  const scopes = new Set<string>();
  // NOTE: reading the localStorage property itself throws when the browser blocks it.
  const raw = (): Storage => storage ?? globalThis.localStorage;

  function read(key: string): string | undefined {
    try {
      return memory.get(key) ?? raw().getItem(key) ?? undefined;
    } catch {
      return memory.get(key);
    }
  }
  function write(key: string, value: string): void {
    try {
      raw().setItem(key, value);
      memory.delete(key);
    } catch {
      memory.set(key, value);
    }
  }
  function remove(key: string): void {
    memory.delete(key);
    try {
      raw().removeItem(key);
    } catch {
      // NOTE: blocked storage holds nothing to remove.
    }
  }
  const chatsKey = (scope: string): string => {
    scopes.add(scope);
    return `${prefix}chats:${scope}`;
  };

  return {
    /** The Web Lock under which tabs make the visitor one at a time. */
    lock: secretKey,
    /** Whether a storage event for key, now removed, means another tab forgot this visitor. */
    owns: (key: string): boolean => key === secretKey || key.startsWith(`${prefix}chats:`),
    secret: (): string | undefined => read(secretKey),
    setSecret: (secret: string): void => write(secretKey, secret),
    dropSecret: (): void => remove(secretKey),
    chats(scope: string): Chats | undefined {
      try {
        const chats = JSON.parse(read(chatsKey(scope)) ?? 'null') as Chats | null;
        if (!chats || !isRef(chats.current)) {
          return undefined;
        }
        return { epoch: Number(chats.epoch), identity: String(chats.identity), current: chats.current, previous: isRef(chats.previous) ? chats.previous : undefined };
      } catch {
        return undefined;
      }
    },
    setChats: (scope: string, chats: Chats): void => write(chatsKey(scope), JSON.stringify(chats)),
    dropChats: (scope: string): void => remove(chatsKey(scope)),
    clear(): void {
      remove(secretKey);
      for (const scope of scopes) {
        remove(chatsKey(scope));
      }
      // NOTE: also the chats of identities not seen on this page.
      try {
        const all = raw();
        for (let i = all.length - 1; i >= 0; i--) {
          const key = all.key(i);
          if (key?.startsWith(prefix)) {
            all.removeItem(key);
          }
        }
      } catch {
        memory.clear();
      }
    },
  };
}

export type Store = ReturnType<typeof createStore>;
