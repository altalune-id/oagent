import { startEmbed } from './frame/embed';
import { init } from './sdk';

Object.assign(window, { oagentWidget: { init } });

const embed = document.getElementById('oagent-embed');
if (embed) {
  const born = Date.now();
  let storage: Storage | undefined;
  try {
    storage = window.sessionStorage;
  } catch {
    // NOTE: blocked storage only costs the draft over a reload.
  }
  startEmbed(embed, {
    parent: window.parent === window ? undefined : window.parent,
    events: window,
    hash: location.hash,
    origin: location.origin,
    init,
    reload: () => location.reload(),
    // NOTE: the monotonic clock can stop while a device sleeps.
    now: () => Math.max(performance.now(), Date.now() - born),
    storage,
    font: (family) => {
      document.body.style.fontFamily = family;
    },
  });
}
