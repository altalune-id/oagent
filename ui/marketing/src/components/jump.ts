export function jumpTo(event: MouseEvent, id: string): HTMLElement | null {
  const target = document.getElementById(id);
  if (!target) {
    return null;
  }
  event.preventDefault();
  target.scrollIntoView();
  history.replaceState(history.state, '', `#${id}`);
  return target;
}
