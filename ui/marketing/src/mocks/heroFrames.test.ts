import { describe, expect, it } from 'vite-plus/test';
import { heroFrames } from './heroFrames';

describe('heroFrames', () => {
  it('shows the finished agent in the final frame', () => {
    expect(heroFrames.final).toEqual({
      typing: false,
      typed: true,
      sendPressing: false,
      loading: false,
      cardShown: true,
      rowsShown: true,
      publishPressing: false,
      published: true,
      tab: 'whatsapp',
      askShown: true,
      approvedShown: true,
      answerShown: true,
      clearing: false,
    });
  });

  it('shows nothing in the empty frame', () => {
    const { tab, ...flags } = heroFrames.empty;
    expect(tab).toBe('whatsapp');
    expect(Object.values(flags).every(flag => flag === false)).toBe(true);
  });

  it('keeps every frame distinct', () => {
    const frames = Object.values(heroFrames).map(frame => JSON.stringify(frame));
    expect(new Set(frames).size).toBe(frames.length);
  });
});
