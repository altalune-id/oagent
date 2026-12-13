import { afterEach, describe, expect, it, vi } from 'vite-plus/test';
import { jumpTo } from './jump';

function click() {
  return new MouseEvent('click', { bubbles: true, cancelable: true });
}

describe('jumpTo', () => {
  afterEach(() => {
    document.body.innerHTML = '';
    history.replaceState(null, '', location.pathname);
  });

  it('scrolls to the target itself and sets the hash, so the browser does not move focus', () => {
    const target = document.createElement('section');
    target.id = 'connect';
    target.scrollIntoView = vi.fn();
    document.body.append(target);
    const event = click();
    expect(jumpTo(event, 'connect')).toBe(target);
    expect(event.defaultPrevented).toBe(true);
    expect(target.scrollIntoView).toHaveBeenCalledTimes(1);
    expect(location.hash).toBe('#connect');
  });

  it('leaves the link alone when the target is missing', () => {
    const event = click();
    expect(jumpTo(event, 'nowhere')).toBeNull();
    expect(event.defaultPrevented).toBe(false);
  });
});
