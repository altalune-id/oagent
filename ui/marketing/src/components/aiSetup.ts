export const AI_SETUP_OPEN = 'ai-setup:open';

export function requestAiSetup(): void {
  window.dispatchEvent(new CustomEvent(AI_SETUP_OPEN));
}
